package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPercentile(t *testing.T) {
	tests := []struct {
		name string
		p    int
		in   []int
		want int
		ok   bool
	}{
		{"basic odd", 50, []int{1, 2, 3, 4, 5}, 3, true},
		{"basic even", 50, []int{1, 2, 3, 4, 5, 6}, 3, true},
		{"unsorted input", 50, []int{5, 1, 4, 2, 3}, 3, true},

		// k = ⌈p·n/100⌉ rounding
		{"p90 exact rank", 90, seq(1, 10), 9, true},
		{"p95 rounds up", 95, seq(1, 10), 10, true},
		{"p99 rounds up", 99, seq(1, 10), 10, true},
		{"p100 is max", 100, seq(1, 10), 10, true},
		{"p1 is min", 1, seq(1, 10), 1, true},
		// float trap: 7/100*100 = 7.000000000000001 would ceil to 8
		{"p7 of 100 no float error", 7, seq(1, 100), 7, true},

		// duplicates: sorted is 5 5 5 5 8 8 20 20 20 100
		{"dups p50", 50, []int{20, 5, 8, 100, 5, 20, 5, 8, 20, 5}, 8, true},
		{"dups p90", 90, []int{20, 5, 8, 100, 5, 20, 5, 8, 20, 5}, 20, true},
		{"dups p99", 99, []int{20, 5, 8, 100, 5, 20, 5, 8, 20, 5}, 100, true},
		{"all same", 50, []int{7, 7, 7, 7}, 7, true},

		// edges
		{"single value p1", 1, []int{42}, 42, true},
		{"single value p100", 100, []int{42}, 42, true},
		{"zero value", 50, []int{0}, 0, true},
		{"max value", 50, []int{maxValue}, maxValue, true},
		{"zero and max p50", 50, []int{0, maxValue}, 0, true},
		{"zero and max p51", 51, []int{0, maxValue}, maxValue, true},
		{"empty", 50, nil, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := histogram{counts: make([]int, maxValue+1)}
			for _, v := range tt.in {
				h.counts[v]++
				h.n++
			}

			got, ok := h.percentile(tt.p)
			if got != tt.want || ok != tt.ok {
				t.Errorf("percentile(%d) of %v = (%d, %t), want (%d, %t)",
					tt.p, tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestRun(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty input", "", "n=0 p50=- p90=- p99=- malformed=0\n"},
		{"blank lines only", "\n  \n", "n=0 p50=- p90=- p99=- malformed=0\n"},
		{"all malformed", "abc\n-1\n60001\n", "n=0 p50=- p90=- p99=- malformed=3\n"},
		{"single zero", "0\n", "n=1 p50=0 p90=0 p99=0 malformed=0\n"},
		{"mixed", "42\n7\nx\n60000\n", "n=3 p50=42 p90=60000 p99=60000 malformed=1\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(nil, strings.NewReader(tt.in), &stdout, &stderr)
			if code != 0 {
				t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
			}
			if got := stdout.String(); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
		})
	}
}

// seq returns the integers from lo to hi inclusive.
func seq(lo, hi int) []int {
	s := make([]int, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		s = append(s, i)
	}
	return s
}
