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

const maxValue = 60000

type Stat struct {
	requests int
	errs     int
	count    []int
	p50_ms   int
	p99_ms   int
}

func (stat *Stat) percentile(p int) int {
	s := 0
	//k = ⌈p·n/100⌉
	k := int(math.Ceil(float64(p*stat.requests) / 100))

	for v, c := range stat.count {
		s += c
		if s >= k {
			return v
		}
	}
	return 0
}

type Report struct {
	service   map[string]*Stat
	malformed int
}

type Prob struct {
	Service string `json:"service"`
	Status  *int   `json:"status"`
	DurMS   *int   `json:"dur_ms"`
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

	data, err := collect(r)

	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if err := report(stdout, data); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func collect(r io.Reader) (*Report, error) {
	report := &Report{service: make(map[string]*Stat)}
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20+2)

	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}

		prob := Prob{}

		if err := json.Unmarshal(line, &prob); err != nil {
			report.malformed++
			continue
		}

		if prob.Service == "" {
			report.malformed++
			continue
		}

		if prob.DurMS == nil || *prob.DurMS < 0 || *prob.DurMS > maxValue {
			report.malformed++
			continue
		}

		if prob.Status == nil || *prob.Status < 100 || *prob.Status >= 600 {
			report.malformed++
			continue
		}

		stat := report.service[prob.Service]
		if stat == nil {
			stat = &Stat{count: make([]int, maxValue+1)}
			report.service[prob.Service] = stat
		}

		stat.count[*prob.DurMS]++
		stat.requests++

		if *prob.Status >= 500 {
			stat.errs++
		}
	}

	for k := range report.service {
		srvStat := report.service[k]
		srvStat.p50_ms = srvStat.percentile(50)
		srvStat.p99_ms = srvStat.percentile(99)

	}

	return report, sc.Err()
}

func report(w io.Writer, data *Report) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "service\trequests\terrors\terr_pct\tp50_ms\tp99_ms")

	names := slices.Collect(maps.Keys(data.service))
	slices.SortFunc(names, func(a, b string) int {
		x, y := data.service[b], data.service[a]
		return cmp.Or(
			cmp.Compare(x.errs*y.requests, y.errs*x.requests),
			cmp.Compare(a, b),
		)
	})

	for _, k := range names {
		st := data.service[k]
		fmt.Fprintf(tw,
			"%s\t%d\t%d\t%.2f\t%d\t%d\n",
			k, st.requests, st.errs, float64(st.errs*100)/float64(st.requests), st.p50_ms, st.p99_ms)
	}

	fmt.Fprintf(tw, "malformed\t%d\n", data.malformed)

	return tw.Flush()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
