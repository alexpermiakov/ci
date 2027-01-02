package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

type result struct {
	body []byte
	err  error
}

// Fail fast (Promise.all/errgroup)
func fetchAll(ctx context.Context, urls []string) ([]result, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var firstErr error
	out := make([]result, len(urls))
	wg := sync.WaitGroup{}
	once := sync.Once{}
	sem := make(chan struct{}, 8)

	for i, url := range urls {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			res, err := fetch(ctx, url)
			if err != nil {
				once.Do(func() {
					firstErr = err
					cancel()
				})
				return
			}
			out[i].body = res
		})
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	return out, nil
}

// Best effort (Promise.allSettled)
func fetchAllSettled(ctx context.Context, urls []string) []result {
	out := make([]result, len(urls))
	wg := sync.WaitGroup{}
	sem := make(chan struct{}, 8)

	for i, url := range urls {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			res, err := fetch(ctx, url)
			out[i].err = err
			out[i].body = res
		})
	}

	wg.Wait()
	return out
}

// First success wins (Promise.any)
func fetchAny(ctx context.Context, urls []string) ([]byte, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	out := []byte{}
	wg := sync.WaitGroup{}
	sem := make(chan struct{}, 8)
	won := false
	mu := sync.Mutex{}
	var errs []error

	for _, url := range urls {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			res, err := fetch(ctx, url)
			mu.Lock()
			defer mu.Unlock()

			if won {
				return
			}
			if err != nil {
				errs = append(errs, err)
				return
			}
			out, won = res, true
			cancel()
		})
	}

	wg.Wait()

	if won {
		return out, nil
	}
	return nil, errors.Join(errs...)
}

// First to finish, good or bad (Promise.race)
func fetchRace(ctx context.Context, urls []string) ([]byte, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg   sync.WaitGroup
		once sync.Once
		body []byte
		err  error
	)

	for _, url := range urls {
		wg.Go(func() {
			b, e := fetch(ctx, url)
			once.Do(func() {
				body, err = b, e
				cancel()
			})
		})
	}

	wg.Wait()
	return body, err
}

func fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Status code: %d", res.StatusCode)
	}

	return io.ReadAll(res.Body)
}

func main() {
	urls := []string{
		"https://go.dev",
		"https://example.com",
		"https://www.iana.org",
	}

	start := time.Now()
	bodies, err := fetchAll(context.Background(), urls)
	elapsed := time.Since(start).Round(time.Millisecond)

	if err != nil {
		fmt.Fprintf(os.Stderr, "failed after %v: %v\n", elapsed, err)
		os.Exit(1)
	}

	for i, b := range bodies {
		fmt.Printf("%s: %d bytes, err: %v\n", urls[i], len(b.body))
	}
	fmt.Printf("fetched %d urls in %v\n", len(urls), elapsed)
}
