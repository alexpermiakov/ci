package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// n=5 p50=42 p90=60000 p99=60000 malformed=5

const maxValue = 60000

type histogram struct {
	counts    []int
	n         int
	malformed int
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: pct [file|-]")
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

	h, err := collect(r)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if err := report(stdout, h); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func collect(r io.Reader) (histogram, error) {
	h := histogram{counts: make([]int, maxValue+1)}
	sc := bufio.NewScanner(r)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}

		v, err := strconv.Atoi(line)
		if err != nil || v < 0 || v > maxValue {
			h.malformed++
			continue
		}

		h.counts[v]++
		h.n++
	}

	return h, sc.Err()
}

func report(w io.Writer, h histogram) error {
	_, err := fmt.Fprintf(w, "n=%d p50=%s p90=%s p99=%s malformed=%d\n",
		h.n, h.formatPct(50), h.formatPct(90), h.formatPct(99), h.malformed)
	return err
}

func (h histogram) formatPct(p int) string {
	v, ok := h.percentile(p)
	if !ok {
		return "-"
	}
	return strconv.Itoa(v)
}

// k = ⌈p·n/100⌉
func (h histogram) percentile(p int) (v int, ok bool) {
	if h.n == 0 {
		return 0, false
	}

	k := int(math.Ceil(float64(p*h.n) / 100))
	s := 0

	for v, c := range h.counts {
		s += c
		if s >= k {
			return v, true
		}
	}

	return 0, false
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
