package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

const (
	requestTimeout = 5 * time.Second // covers DNS, connecting and reading the body
	maxBodySize    = 10 << 20        // 10 MB, counted after unzipping
)

var client = newClient()

func newClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableKeepAlives = true
	return &http.Client{Transport: t, Timeout: requestTimeout}
}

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

	res, err := client.Do(req)
	if err != nil {
		return result{url: url, err: err}
	}
	defer res.Body.Close()

	bodySize, err := io.Copy(io.Discard, io.LimitReader(res.Body, maxBodySize+1))
	if err != nil {
		return result{url: url, err: err}
	}
	if bodySize > maxBodySize {
		return result{url: url, status: res.StatusCode, err: fmt.Errorf("body is larger than %d bytes", maxBodySize)}
	}

	return result{url, res.StatusCode, int(bodySize), nil}
}

func workerPool(ctx context.Context, urls <-chan string, n int) (<-chan result, error) {
	if n < 1 {
		return nil, fmt.Errorf("n must be at least 1, got %d", n)
	}

	results := make(chan result)
	wg := sync.WaitGroup{}

	for range n {
		wg.Go(func() {
			for url := range urls {
				results <- process(ctx, url)
			}
		})
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	return results, nil
}

func readURLs(ctx context.Context, r io.Reader, urls chan<- string) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		select {
		case urls <- scanner.Text():
		case <-ctx.Done():
			return nil
		}
	}

	return scanner.Err()
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pool", flag.ContinueOnError)
	fs.SetOutput(stderr)
	n := fs.Int("n", 1000, "number of workers")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: pool [-n workers] <file with one URL per line>")
		return 2
	}

	file, err := os.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer file.Close()

	urls := make(chan string)
	var readErr error

	go func() {
		readErr = readURLs(ctx, file, urls)
		close(urls)
	}()

	results, err := workerPool(ctx, urls, *n)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	for res := range results {
		fmt.Fprint(stdout, res.url, " ")
		if res.err != nil {
			fmt.Fprintln(stdout, res.err)
		} else {
			fmt.Fprintln(stdout, res.status, res.bodySize)
		}
	}

	if readErr != nil {
		fmt.Fprintln(stderr, "reading URLs:", readErr)
		return 1
	}

	return 0
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
