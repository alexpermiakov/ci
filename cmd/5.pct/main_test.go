package main

import "testing"

func TestPercentile(t *testing.T) {
	tests := []struct {
		name string
		p    int
		in   []int
		want int
	}{
		{"basic odd", 50, []int{1, 2, 3, 4, 5}, 3},
		{"basic even", 50, []int{1, 2, 3, 4, 5, 6}, 3},
		{"unsorted input", 50, []int{5, 1, 4, 2, 3}, 3},

		// k = ⌈p·n/100⌉ rounding
		{"p90 exact rank", 90, seq(1, 10), 9},
		{"p95 rounds up", 95, seq(1, 10), 10},
		{"p99 rounds up", 99, seq(1, 10), 10},
		{"p100 is max", 100, seq(1, 10), 10},
		{"p1 is min", 1, seq(1, 10), 1},
		// float trap: 7/100*100 = 7.000000000000001 would ceil to 8
		{"p7 of 100 no float error", 7, seq(1, 100), 7},

		// duplicates: sorted is 5 5 5 5 8 8 20 20 20 100
		{"dups p50", 50, []int{20, 5, 8, 100, 5, 20, 5, 8, 20, 5}, 8},
		{"dups p90", 90, []int{20, 5, 8, 100, 5, 20, 5, 8, 20, 5}, 20},
		{"dups p99", 99, []int{20, 5, 8, 100, 5, 20, 5, 8, 20, 5}, 100},
		{"all same", 50, []int{7, 7, 7, 7}, 7},

		// edges
		{"single value p1", 1, []int{42}, 42},
		{"single value p100", 100, []int{42}, 42},
		{"zero value", 50, []int{0}, 0},
		{"max value", 50, []int{max}, max},
		{"zero and max p50", 50, []int{0, max}, 0},
		{"zero and max p51", 51, []int{0, max}, max},
		{"empty", 50, nil, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := histogram{counts: make([]int, max+1)}
			for _, v := range tt.in {
				h.counts[v]++
				h.n++
			}

			got := h.percentile(tt.p)
			if got != tt.want {
				t.Errorf("percentile(%d) of %v = %d, want %d", tt.p, tt.in, got, tt.want)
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
