package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"syscall"
)

// sfDataless is SF_DATALESS from macOS's sys/stat.h: the file's contents are
// in the cloud, and reading it would download them.
const sfDataless = 0x40000000

func isCloudOnly(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Flags&sfDataless != 0
}

const (
	firstKB   = 1024
	wholeFile = math.MaxInt64
)

type fileKey struct {
	size int64
	hash string
}

type group struct {
	size  int64
	paths []string
}

func (g group) wasted() int64 {
	return g.size * int64(len(g.paths)-1)
}

func humanSize(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	size := float64(n) / 1000
	for _, unit := range []string{"KB", "MB", "GB"} {
		if size < 1000 {
			return fmt.Sprintf("%.1f %s", size, unit)
		}
		size /= 1000
	}
	return fmt.Sprintf("%.1f TB", size)
}

func printGroups(w io.Writer, root string, groups []group) {
	if len(groups) == 0 {
		fmt.Fprintln(w, "No duplicates found.")
		return
	}

	slices.SortFunc(groups, func(a, b group) int {
		return cmp.Or(cmp.Compare(b.size, a.size), cmp.Compare(a.paths[0], b.paths[0]))
	})

	var extra int
	var wasted int64
	for _, g := range groups {
		fmt.Fprintf(w, "%s x %d copies (%s wasted)\n", humanSize(g.size), len(g.paths), humanSize(g.wasted()))
		for _, path := range g.paths {
			fmt.Fprintf(w, "  %s\n", filepath.Join(root, path))
		}
		fmt.Fprintln(w)
		extra += len(g.paths) - 1
		wasted += g.wasted()
	}
	fmt.Fprintf(w, "Groups: %d, extra copies: %d, wasted: %s\n", len(groups), extra, humanSize(wasted))
}

func hashFile(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func groupBySize(ctx context.Context, fsys fs.FS) (map[fileKey][]string, error) {
	var errs []error
	groups := map[fileKey][]string{}

	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == "." {
				return err
			}
			errs = append(errs, err)
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		if isCloudOnly(info) {
			errs = append(errs, fmt.Errorf("skipped cloud-only file: %s", path))
			return nil
		}

		key := fileKey{size: info.Size()}
		groups[key] = append(groups[key], path)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return groups, errors.Join(errs...)
}

func calc(fsys fs.FS, path string, limit int64) (string, error) {
	f, err := fsys.Open(path)
	if err != nil {
		return "", err
	}
	hash, err := hashFile(io.LimitReader(f, limit))
	f.Close()
	return hash, err
}

type pathmeta struct {
	path string
	size int64
}

func groupByHash(ctx context.Context, fsys fs.FS, candidates map[fileKey][]string, limit int64) (map[fileKey][]string, error) {
	numCores := runtime.GOMAXPROCS(0)
	errs := []error{}
	pathchan := make(chan pathmeta)
	groups := map[fileKey][]string{}

	go func() {
		defer close(pathchan)
		for candidate, paths := range candidates {
			if len(paths) == 1 {
				continue
			}
			for _, path := range paths {
				select {
				case pathchan <- pathmeta{path, candidate.size}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	wg := sync.WaitGroup{}
	mu := sync.Mutex{}

	for range numCores {
		wg.Go(func() {
			for m := range pathchan {
				hash, err := calc(fsys, m.path, limit)

				mu.Lock()
				if err != nil {
					errs = append(errs, err)
				} else {
					key := fileKey{m.size, hash}
					groups[key] = append(groups[key], m.path)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	for _, paths := range groups {
		slices.Sort(paths)
	}

	return groups, errors.Join(errs...)
}

func find(ctx context.Context, fsys fs.FS) ([]group, error) {
	bySize, sizeErr := groupBySize(ctx, fsys)
	byFirstKB, firstKBErr := groupByHash(ctx, fsys, bySize, firstKB)
	byFullHash, fullHashErr := groupByHash(ctx, fsys, byFirstKB, wholeFile)

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	groups := []group{}
	for key, paths := range byFullHash {
		if len(paths) > 1 {
			groups = append(groups, group{size: key.size, paths: paths})
		}
	}

	return groups, errors.Join(sizeErr, firstKBErr, fullHashErr)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("dupes", flag.ContinueOnError)
	if err := fset.Parse(args); err != nil || fset.NArg() == 0 {
		fmt.Fprintln(stderr, "usage dupes ./dir")
		return 2
	}
	searchDir, err := filepath.Abs(fset.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	groups, err := find(ctx, os.DirFS(searchDir))
	if len(groups) > 0 || err == nil {
		printGroups(stdout, searchDir, groups)
	}
	if err != nil {
		fmt.Fprintf(stderr, "dupes: could not check everything in %s:\n%v\n", searchDir, err)
		return 1
	}

	return 0
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
