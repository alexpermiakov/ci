package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"runtime"
	"slices"
	"sync"
	"text/tabwriter"
)

const (
	maxDurMS        = 60000
	maxLineLen      = 1<<20 + 2
	rangesPerWorker = 4
)

type stat struct {
	requests int
	errs     int
	count    []int // count[ms] = number of requests that took ms milliseconds
}

// k = ⌈p·n/100⌉.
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

	f, err := os.Open(args[0])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer f.Close()

	cores := runtime.GOMAXPROCS(0)

	reports := make([]*report, cores)
	wg := sync.WaitGroup{}

	fi, err := f.Stat()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fsize := fi.Size()

	ranges := cores * rangesPerWorker
	b, err := splitPoints(f, fsize, ranges)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	todo := make(chan int, ranges)
	for r := range ranges {
		todo <- r
	}
	close(todo)

	errs := make([]error, cores)
	for w := range cores {
		wg.Go(func() {
			reports[w] = &report{services: make(map[string]*stat)}
			for r := range todo {
				if err := collect(io.NewSectionReader(f, b[r], b[r+1]-b[r]), reports[w]); err != nil {
					errs[w] = err
					return
				}
			}
		})
	}

	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	rep := mergeReports(reports)

	if err := rep.print(stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func splitPoints(f *os.File, size int64, n int) ([]int64, error) {
	b := make([]int64, n+1)
	b[n] = size

	for i := 1; i < n; i++ {
		raw := size * int64(i) / int64(n)
		br := bufio.NewReader(io.NewSectionReader(f, raw, size-raw))
		line, err := br.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		b[i] = raw + int64(len(line))
	}

	return b, nil
}

func mergeReports(reports []*report) *report {
	rep := &report{services: make(map[string]*stat)}

	for _, report := range reports {
		rep.malformed += report.malformed
		for k, v := range report.services {
			dst := rep.services[k]
			if dst == nil {
				rep.services[k] = v
				continue
			}
			dst.requests += v.requests
			dst.errs += v.errs
			for ms, c := range v.count {
				dst.count[ms] += c
			}
		}
	}

	return rep
}

func collect(r io.Reader, rep *report) error {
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

	return sc.Err()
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
