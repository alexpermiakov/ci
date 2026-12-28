package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

type result struct {
	url      string
	status   int
	bodySize int
	err      error
}

func process(ctx context.Context, url string) (result, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)

	if err != nil {
		return result{}, err
	}

	client := &http.Client{}

	res, err := client.Do(req)
	if err != nil {
		return result{}, err
	}

	defer res.Body.Close()

	bodySize, err := io.Copy(io.Discard, res.Body)
	if err != nil {
		return result{}, err
	}

	return result{url: url, status: res.StatusCode, bodySize: int(bodySize)}, nil
}

func workerPool(ctx context.Context, urls []string, n int) ([]result, error) {
	if n < 1 {
		return nil, fmt.Errorf("n must be at least 1, got %d", n)
	}

	jobs := make(chan string)

	go func() {
		defer close(jobs)
		for _, u := range urls {
			jobs <- u
		}
	}()

	results := make(chan result, len(urls))
	wg := sync.WaitGroup{}

	for range n {
		wg.Go(func() {
			for u := range jobs {
				if ctx.Err() != nil {
					results <- result{url: u, err: fmt.Errorf("not tried: %w", ctx.Err())}
					continue
				}
				r, err := process(ctx, u)
				if err != nil {
					r = result{url: u, err: err}
				}
				results <- r
			}
		})
	}

	wg.Wait()
	close(results)

	out := []result{}

	for r := range results {
		out = append(out, r)
	}

	return out, nil
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	urls := []string{
		"https://go.dev",
		"https://pkg.go.dev",
		"https://kubernetes.io",
		"https://github.com",
		"https://example.com",
	}

	results, err := workerPool(ctx, urls, 3)
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	for _, r := range results {
		if r.err != nil {
			fmt.Printf("%s error: %v\n", r.url, r.err)
			continue
		}
		fmt.Printf("%s status=%d size=%d\n", r.url, r.status, r.bodySize)
	}
}
