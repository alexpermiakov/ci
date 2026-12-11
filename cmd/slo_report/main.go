package main

import (
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"text/tabwriter"
)

const (
	maxDurMS   = 60000
	maxLineLen = 1<<20 + 2
)

type stat struct {
	requests int
	errs     int
	count    []int // count[ms] = number of requests that took ms milliseconds
}

// percentile returns the nearest-rank p-th percentile: k = ⌈p·n/100⌉.
func (s *stat) percentile(p int) int {
	k := int(math.Ceil(float64(p*s.requests) / 100))
	seen := 0
	for ms, c := range s.count {
		seen += c
		if seen >= k {
			return ms
		}
	}
	return 0
}

func (s *stat) errPct() float64 {
	return float64(s.errs*100) / float64(s.requests)
}

type report struct {
	services  map[string]*stat
	malformed int
}

type entry struct {
	Service string `json:"service"`
	Status  *int   `json:"status"`
	DurMS   *int   `json:"dur_ms"`
}

func (e *entry) valid() bool {
	return e.Service != "" &&
		e.DurMS != nil && *e.DurMS >= 0 && *e.DurMS <= maxDurMS &&
		e.Status != nil && *e.Status >= 100 && *e.Status < 600
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: slo_report [file|-]")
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

	br := bufio.NewReader(r)
	r = br

	if head, _ := br.Peek(2); bytes.Equal(head, []byte{0x1f, 0x8b}) {
		zr, err := gzip.NewReader(br)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer zr.Close()
		r = zr
	}

	rep, err := collect(r)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if err := rep.print(stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func collect(r io.Reader) (*report, error) {
	rep := &report{services: make(map[string]*stat)}
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, maxLineLen)

	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}

		var e entry
		if err := json.Unmarshal(line, &e); err != nil || !e.valid() {
			rep.malformed++
			continue
		}

		s := rep.services[e.Service]
		if s == nil {
			s = &stat{count: make([]int, maxDurMS+1)}
			rep.services[e.Service] = s
		}

		s.count[*e.DurMS]++
		s.requests++
		if *e.Status >= 500 {
			s.errs++
		}
	}

	return rep, sc.Err()
}

func (rep *report) print(w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "service\trequests\terrors\terr_pct\tp50_ms\tp99_ms")

	names := slices.Collect(maps.Keys(rep.services))
	slices.SortFunc(names, func(a, b string) int {
		sa, sb := rep.services[a], rep.services[b]
		return cmp.Or(
			-cmp.Compare(sa.errs*sb.requests, sb.errs*sa.requests),
			cmp.Compare(a, b),
		)
	})

	for _, name := range names {
		s := rep.services[name]
		fmt.Fprintf(tw, "%s\t%d\t%d\t%.2f\t%d\t%d\n",
			name, s.requests, s.errs, s.errPct(), s.percentile(50), s.percentile(99))
	}

	fmt.Fprintf(tw, "malformed\t%d\n", rep.malformed)

	return tw.Flush()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
