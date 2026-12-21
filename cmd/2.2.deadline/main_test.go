package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestRunJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		fast := &job{name: "fast", duration: 100 * time.Millisecond}
		slow := &job{name: "slow", duration: 3 * time.Second}

		start := time.Now()
		runJobs(ctx, []*job{fast, slow})

		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("elapsed = %v, want %v", elapsed, time.Second)
		}
		if fast.err != nil {
			t.Errorf("fast.err = %v, want nil", fast.err)
		}
		if !errors.Is(slow.err, context.DeadlineExceeded) {
			t.Errorf("slow.err = %v, want %v", slow.err, context.DeadlineExceeded)
		}
	})
}
