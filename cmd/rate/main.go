package main

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
)

type counts struct {
	requests, errs int
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: rate [file|-]")
		return 2
	}

	in := stdin
	if len(args) == 1 && args[0] != "-" {
		f, err := os.Open(args[0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()
		in = f
	}

	stats, malformed, err := summarize(in)
	if err == nil {
		err = writeReport(stdout, stats, malformed)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func summarize(r io.Reader) (stats map[string]*counts, malformed int, err error) {
	stats = map[string]*counts{}
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20+2)

	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}

		if len(f) != 2 || len(f[1]) != 3 {
			malformed++
			continue
		}
		status, err := strconv.Atoi(f[1])
		if err != nil || status < 100 || status > 599 {
			malformed++
			continue
		}

		c := stats[f[0]]
		if c == nil {
			c = &counts{}
			stats[f[0]] = c
		}
		c.requests++
		if status >= 500 {
			c.errs++
		}
	}
	if err := sc.Err(); err != nil {
		return nil, 0, err
	}
	return stats, malformed, nil
}

func writeReport(w io.Writer, stats map[string]*counts, malformed int) error {
	names := slices.Collect(maps.Keys(stats))
	slices.SortFunc(names, func(a, b string) int {
		x, y := stats[a], stats[b]
		return cmp.Or(cmp.Compare(y.errs*x.requests, x.errs*y.requests), cmp.Compare(a, b))
	})

	bw := bufio.NewWriter(w)
	fmt.Fprintln(bw, "service\trequests\terrors\terr_pct")
	for _, n := range names {
		c := stats[n]
		fmt.Fprintf(bw, "%s\t%d\t%d\t%.2f\n", n, c.requests, c.errs, 100*float64(c.errs)/float64(c.requests))
	}
	fmt.Fprintf(bw, "malformed\t%d\n", malformed)
	return bw.Flush()
}
