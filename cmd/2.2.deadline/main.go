package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

func run(signalCtx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("deadline", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "usage: %s -d duration [file|-]\n", fs.Name())
		fs.PrintDefaults()
	}
	d := fs.Duration("d", 0, "time limit for the whole run, e.g. 500ms or 2s (required)")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *d <= 0 {
		fmt.Fprintln(stderr, "-d must be a positive duration")
		fs.Usage()
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "at most one input file")
		fs.Usage()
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
	runJobs(ctx, jobs)
	elapsed := time.Since(start)

	for _, j := range jobs {
		if j.err != nil {
			fmt.Fprintf(stdout, "%s canceled (%v)\n", j.name, j.err)
		} else {
			fmt.Fprintln(stdout, j.name, "done")
		}
	}
	fmt.Fprintf(stderr, "elapsed=%dms\n", elapsed.Milliseconds())

	if signalCtx.Err() != nil {
		if se, ok := errors.AsType[signalError](context.Cause(signalCtx)); ok {
			return 128 + int(se.sig)
		}
		return 130
	}
	return 0
}

type signalError struct{ sig syscall.Signal }

func (e signalError) Error() string { return e.sig.String() + " signal received" }

type job struct {
	name     string
	duration time.Duration
	err      error
}

func parseJobs(r io.Reader) ([]*job, error) {
	jobs := []*job{}
	sc := bufio.NewScanner(r)

	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		name := fields[0]
		duration, err := time.ParseDuration(fields[1])
		if err != nil || duration < 0 {
			continue
		}
		jobs = append(jobs, &job{name: name, duration: duration})
	}

	return jobs, sc.Err()
}

func runJobs(ctx context.Context, jobs []*job) {
	wg := sync.WaitGroup{}

	for _, j := range jobs {
		wg.Go(func() {
			select {
			case <-ctx.Done():
				j.err = ctx.Err()
			case <-time.After(j.duration):
			}
		})
	}

	wg.Wait()
}

func main() {
	signalCtx, cancel := context.WithCancelCause(context.Background())
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		s := <-sigs
		cancel(signalError{s.(syscall.Signal)})
	}()

	code := run(signalCtx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	signal.Stop(sigs)
	os.Exit(code)
}
