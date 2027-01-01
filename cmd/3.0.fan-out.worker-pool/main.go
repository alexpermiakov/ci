package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	requestTimeout = 5 * time.Second // covers DNS, connecting and reading the body
	maxBodySize    = 10 << 20        // 10 MB, counted after unzipping
)

var client = newClient()

func newClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableKeepAlives = true
	return &http.Client{Transport: t, Timeout: requestTimeout}
}

type result struct {
	url      string
	status   int
	bodySize int
	err      error
}

type signalError struct {
	sig syscall.Signal
}

func (e signalError) Error() string {
	return e.sig.String() + " signal received"
}

func process(ctx context.Context, url string) result {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return result{url: url, err: err}
	}

	res, err := client.Do(req)
	if err != nil {
		return result{url: url, err: err}
	}
	defer res.Body.Close()

	bodySize, err := io.Copy(io.Discard, io.LimitReader(res.Body, maxBodySize+1))
	if err != nil {
		return result{url: url, err: err}
	}
	if bodySize > maxBodySize {
		return result{url: url, status: res.StatusCode, err: fmt.Errorf("body is larger than %d bytes", maxBodySize)}
	}

	return result{url, res.StatusCode, int(bodySize), nil}
}

func workerPool(ctx context.Context, urls <-chan string, n int) (<-chan result, error) {
	if n < 1 {
		return nil, fmt.Errorf("n must be at least 1, got %d", n)
	}

	results := make(chan result)
	wg := sync.WaitGroup{}

	for range n {
		wg.Go(func() {
			for url := range urls {
				results <- process(ctx, url)
			}
		})
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	return results, nil
}

func readDone(f *os.File) (map[string]bool, error) {
	done := map[string]bool{}
	var size int64

	r := bufio.NewReader(f)
	for {
		line, err := r.ReadString('\n')
		if err == io.EOF {
			return done, f.Truncate(size)
		}
		if err != nil {
			return nil, err
		}
		size += int64(len(line))

		if fields := strings.Fields(line); len(fields) == 3 {
			if _, err := strconv.Atoi(fields[1]); err == nil {
				done[fields[0]] = true
			}
		}
	}
}

func readURLs(ctx context.Context, r io.Reader, done map[string]bool, urls chan<- string) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		url := scanner.Text()
		if done[url] {
			continue
		}
		select {
		case urls <- url:
		case <-ctx.Done():
			return nil
		}
	}

	return scanner.Err()
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pool", flag.ContinueOnError)
	fs.SetOutput(stderr)
	n := fs.Int("n", 1000, "number of workers")
	output := fs.String("o", "results.txt", "results file; URLs already in it are skipped (default: print to stdout)")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: pool [-n workers] [-o results] <file with one URL per line>")
		return 2
	}

	file, err := os.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer file.Close()

	done := map[string]bool{}
	if *output != "" {
		f, err := os.OpenFile(*output, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()

		done, err = readDone(f)
		if err != nil {
			fmt.Fprintln(stderr, "reading previous results:", err)
			return 1
		}
		stdout = f
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	urls := make(chan string)
	var readErr error

	go func() {
		readErr = readURLs(ctx, file, done, urls)
		close(urls)
	}()

	results, err := workerPool(ctx, urls, *n)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	out := bufio.NewWriter(stdout)
	for res := range results {
		if res.err != nil && ctx.Err() != nil {
			continue
		}
		fmt.Fprint(out, res.url, " ")
		if res.err != nil {
			fmt.Fprintln(out, res.err)
		} else {
			fmt.Fprintln(out, res.status, res.bodySize)
		}
		if out.Flush() != nil {
			cancel()
		}
	}

	if err := out.Flush(); err != nil {
		fmt.Fprintln(stderr, "writing results:", err)
		return 1
	}

	if readErr != nil {
		fmt.Fprintln(stderr, "reading URLs:", readErr)
		return 1
	}

	if ctx.Err() != nil {
		cause := context.Cause(ctx)
		fmt.Fprintln(stderr, "stopped early:", cause)
		var e signalError
		if errors.As(cause, &e) {
			return 128 + int(e.sig)
		}
		return 1
	}

	return 0
}

func main() {
	ctx, cancel := context.WithCancelCause(context.Background())

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigs
		cancel(signalError{sig.(syscall.Signal)})
	}()

	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
