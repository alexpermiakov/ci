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

const max = 60000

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

	report(stdout, h)

	return 0
}

func collect(r io.Reader) (histogram, error) {
	h := histogram{counts: make([]int, max+1)}
	sc := bufio.NewScanner(r)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}

		v, err := strconv.Atoi(line)
		if err != nil || v < 0 || v > max {
			h.malformed++
			continue
		}

		h.counts[v]++
		h.n++
	}

	return h, sc.Err()
}

func report(w io.Writer, h histogram) {
	fmt.Fprintf(w, "n=%d p50=%d p90=%d p99=%d malformed=%d\n",
		h.n, h.percentile(50), h.percentile(90), h.percentile(99), h.malformed)
}

// The target index is k = ⌈p·n/100⌉
func (h histogram) percentile(p int) int {
	if h.n == 0 {
		return 0
	}

	k := int(math.Ceil(float64(p*h.n) / 100))
	s := 0

	for v, c := range h.counts {
		s += c
		if s >= k {
			return v
		}
	}

	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
