package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"
)

func run(signalCtx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("deadline", flag.ContinueOnError)
	fs.SetOutput(stderr)
	d := fs.Duration("d", 0, "deadline before jobs cancelation")

	if err := fs.Parse(args); err != nil || fs.NArg() > 1 || *d <= 0 {
		fmt.Fprintf(stderr, "usage: deadline -d 1s [file|-]\n")
		return 2
	}

	r := stdin
	if fs.NArg() == 1 && fs.Arg(0) != "-" {
		f, err := os.Open(fs.Arg(0))
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()
		r = f
	}

	jobs, err := parseJobs(r)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	ctx, cancel := context.WithTimeout(signalCtx, *d)
	defer cancel()

	start := time.Now()
	if err := runJobs(ctx, jobs); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	elapsed := time.Since(start)

	for _, job := range jobs {
		if job.err != nil {
			fmt.Fprintf(stdout, "%s canceled (%v)\n", job.name, job.err)
		} else {
			fmt.Fprintln(stdout, job.name, "done")
		}
	}
	fmt.Fprintf(stdout, "elapsed=%v\n", elapsed)

	return 0
}

type job struct {
	name     string
	duration time.Duration
	err      error
}

func parseJobs(r io.Reader) ([]*job, error) {
	jobs := []*job{}
	sc := bufio.NewScanner(r)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := fields[0]
		duration, err := time.ParseDuration(fields[1])
		if err != nil {
			continue
		}
		jobs = append(jobs, &job{name: name, duration: duration})
	}

	return jobs, sc.Err()
}

func runJobs(ctx context.Context, jobs []*job) error {
	wg := sync.WaitGroup{}

	for _, job := range jobs {
		wg.Go(func() {
			select {
			case <-ctx.Done():
				job.err = ctx.Err()
			case <-time.After(job.duration):
			}
		})
	}

	wg.Wait()
	return nil
}

func main() {
	signalCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(run(signalCtx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
