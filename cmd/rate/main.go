package main

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
)

type serviceStats struct {
	requests int
	errs     int
}

func (s serviceStats) errPct() float64 {
	return float64(s.errs) / float64(s.requests) * 100
}

type summary struct {
	services  map[string]*serviceStats
	malformed int
}

func newSummary() *summary {
	return &summary{services: map[string]*serviceStats{}}
}

func (s *summary) addLine(line []byte) {
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}

	service, status, ok := parseLine(line)
	if !ok {
		s.malformed++
		return
	}

	st := s.services[string(service)]
	if st == nil {
		st = &serviceStats{}
		s.services[string(service)] = st
	}
	st.requests++

	if status >= 500 {
		st.errs++
	}
}

func run(args []string, r io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: rate [file|-]")
		return 2
	}

	in := r
	if len(args) == 1 && args[0] != "-" {
		f, err := os.Open(args[0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()
		in = f
	}

	sum, err := summarize(in)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	bw := bufio.NewWriter(stdout)
	err = writeReport(bw, sum)
	if ferr := bw.Flush(); err == nil {
		err = ferr
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func summarize(r io.Reader) (*summary, error) {
	sum := newSummary()
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		sum.addLine(sc.Bytes())
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return sum, nil
}

func writeReport(w io.Writer, sum *summary) error {
	if _, err := fmt.Fprintln(w, "service\trequests\terrors\terr_pct"); err != nil {
		return err
	}

	names := slices.Collect(maps.Keys(sum.services))
	slices.SortFunc(names, func(a, b string) int {
		x, y := sum.services[a], sum.services[b]
		return cmp.Or(
			cmp.Compare(y.errs*x.requests, x.errs*y.requests),
			cmp.Compare(a, b),
		)
	})

	for _, name := range names {
		st := sum.services[name]
		if _, err := fmt.Fprintf(w, "%s\t%d\t%d\t%.2f\n", name, st.requests, st.errs, st.errPct()); err != nil {
			return err
		}
	}

	_, err := fmt.Fprintf(w, "malformed\t%d\n", sum.malformed)
	return err
}

func parseLine(line []byte) (service []byte, status int, ok bool) {
	fields := bytes.Fields(line)
	if len(fields) != 2 {
		return nil, 0, false
	}
	status, ok = parseStatus(fields[1])
	if !ok {
		return nil, 0, false
	}
	return fields[0], status, true
}

func parseStatus(status []byte) (int, bool) {
	if len(status) != 3 || status[0] < '1' || status[0] > '5' {
		return 0, false
	}
	code := 0
	for _, c := range status {
		if c < '0' || c > '9' {
			return 0, false
		}
		code = code*10 + int(c-'0')
	}
	return code, true
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
