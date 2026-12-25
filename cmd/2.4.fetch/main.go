package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	notifyCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	code := run(notifyCtx, os.Args[1:], os.Stdout, os.Stderr)
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	timeout := fs.Duration("timeout", 2*time.Second, "cancel request after timeout")

	if err := fs.Parse(args); err != nil || fs.NArg() != 1 {
		fmt.Fprintf(stderr, "usage: fetch -timeout 500ms URL\n")
		return 2
	}

	url := fs.Arg(0)
	client := &http.Client{}

	timeoutCtx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	code, bodySize, err := fetch(timeoutCtx, client, url)

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintln(stdout, "timeout")
		} else {
			fmt.Fprintln(stdout, "error")
			fmt.Fprintln(stderr, err)
		}
		return 0
	}

	fmt.Fprintf(stdout, "%d %d\n", code, bodySize)

	return 0
}

func fetch(ctx context.Context, client *http.Client, url string) (int, int64, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return 0, 0, err
	}

	res, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}

	defer res.Body.Close()

	size, err := io.Copy(io.Discard, res.Body)
	if err != nil {
		return 0, 0, err
	}

	return res.StatusCode, size, nil
}
