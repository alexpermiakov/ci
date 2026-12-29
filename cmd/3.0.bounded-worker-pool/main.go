package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

type result struct {
	url      string
	status   int
	bodySize int
	err      error
}

func process(ctx context.Context, url string) result {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return result{url: url, err: err}
	}

	client := &http.Client{}
	res, err := client.Do(req)
	if err != nil {
		return result{url: url, err: err}
	}
	defer res.Body.Close()

	bodySize, err := io.Copy(io.Discard, res.Body)
	if err != nil {
		return result{url: url, err: err}
	}

	return result{url, res.StatusCode, int(bodySize), nil}
}

func workerPool(ctx context.Context, urls []string, n int) ([]result, error) {
	if n < 1 {
		return nil, fmt.Errorf("n must be at least 1, got %d", n)
	}

	jobs := make(chan string)
	wg := sync.WaitGroup{}
	results := make(chan result, len(urls))

	go func() {
		defer close(jobs)
		for _, url := range urls {
			jobs <- url
		}
	}()

	for range n {
		wg.Go(func() {
			for url := range jobs {
				if err := ctx.Err(); err != nil {
					results <- result{url: url, err: err}
					continue
				}
				res := process(ctx, url)
				results <- res
			}
		})
	}

	wg.Wait()
	close(results)

	out := []result{}
	for res := range results {
		out = append(out, res)
	}

	return out, nil
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 1400*time.Millisecond)
	defer cancel()

	urls := []string{
		"https://go.dev/",
		"https://k8s.io",
		"https://pkg.go.dev/",
		"https://gobyexample.com/",
		"https://handbook.modular.com/",
	}

	results, err := workerPool(ctx, urls, 5)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	for _, res := range results {
		fmt.Print(res.url, " ")
		if res.err != nil {
			fmt.Println(res.err)
		} else {
			fmt.Println(res.status, res.bodySize)
		}
	}
}
