package main

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestMergeStopsOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		res := merge(ctx, logSource(ctx), sensorSource(ctx))

		got := []string{<-res, <-res, <-res}
		want := []string{"log: 0", "sensor: 0", "log: 1"}
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}

		time.Sleep(time.Second)
		cancel()
		synctest.Wait()

		if v, ok := <-res; ok {
			t.Errorf("got %q after cancel, want a closed channel", v)
		}
	})
}
