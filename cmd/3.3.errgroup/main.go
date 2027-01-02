package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"golang.org/x/sync/errgroup"
)

func fetchAll(ctx context.Context, urls []string) ([][]byte, error) {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(8)
	bodies := make([][]byte, len(urls))
	for i, u := range urls {
		g.Go(func() error {
			b, err := fetch(ctx, u)
			if err != nil {
				return err
			}
			bodies[i] = b
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return bodies, nil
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
		fmt.Printf("%s: %d bytes\n", urls[i], len(b))
	}
	fmt.Printf("fetched %d urls in %v\n", len(urls), elapsed)
}
