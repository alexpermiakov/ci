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

type stat struct {
	requests, errs int
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: rate [file|-]")
		return 2
	}

	r := stdin

	if len(args) == 1 && args[0] != "-" {
		f, err := os.Open(args[0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()
		r = f
	}

	summary, malformed, err := summarize(r)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if err := writeReport(stdout, summary, malformed); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func summarize(r io.Reader) (map[string]*stat, int, error) {
	stats := map[string]*stat{}
	malformed := 0
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1_000_000)

	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}

		if len(fields) != 2 || len(fields[1]) != 3 {
			malformed++
			continue
		}

		service := fields[0]
		status, err := strconv.Atoi(fields[1])

		if err != nil || status < 100 || status >= 600 {
			malformed++
			continue
		}

		if stats[service] == nil {
			stats[service] = &stat{}
		}

		stats[service].requests++
		if status >= 500 {
			stats[service].errs++
		}
	}

	if err := sc.Err(); err != nil {
		return nil, 0, err
	}

	return stats, malformed, nil
}

func writeReport(w io.Writer, stats map[string]*stat, malformed int) error {
	bw := bufio.NewWriter(w)

	if _, err := fmt.Fprintln(bw, "service\trequests\terrors\terr_cnt"); err != nil {
		return err
	}

	services := slices.Collect(maps.Keys(stats))
	slices.SortFunc(services, func(a, b string) int {
		x, y := stats[a], stats[b]
		return cmp.Or(
			cmp.Compare(y.errs*x.requests, x.errs*y.requests),
			cmp.Compare(a, b),
		)
	})

	for _, service := range services {
		e := stats[service]
		if _, err := fmt.Fprintf(bw, "%s\t%d\t%d\t%.2f\n", service, e.requests, e.errs, 100*float64(e.errs)/float64(e.requests)); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintf(bw, "\nmalformed %d\n", malformed); err != nil {
		return err
	}

	return bw.Flush()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
