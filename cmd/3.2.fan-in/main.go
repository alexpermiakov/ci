package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

func logSource(ctx context.Context) <-chan string {
	ch := make(chan string)

	go func() {
		defer close(ch)
		i := 0

		for {
			select {
			case <-ctx.Done():
				return

			case <-time.After(200 * time.Millisecond):
				select {
				case <-ctx.Done():
					return
				case ch <- fmt.Sprintf("log: %d", i):
				}
			}
			i++
		}
	}()

	return ch
}

func sensorSource(ctx context.Context) <-chan string {
	ch := make(chan string)

	go func() {
		defer close(ch)
		i := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(300 * time.Millisecond):
				select {
				case <-ctx.Done():
					return
				case ch <- fmt.Sprintf("sensor: %d", i):
				}
			}
			i++
		}
	}()

	return ch
}

func merge(ctx context.Context, chs ...<-chan string) <-chan string {
	res := make(chan string)
	wg := sync.WaitGroup{}

	for _, ch := range chs {
		wg.Go(func() {
			for c := range ch {
				select {
				case <-ctx.Done():
					return
				case res <- c:
				}
			}
		})
	}

	go func() {
		wg.Wait()
		close(res)
	}()

	return res
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	res := merge(
		ctx,
		logSource(ctx),
		sensorSource(ctx),
	)

	for v := range res {
		fmt.Println(v)
	}
}
