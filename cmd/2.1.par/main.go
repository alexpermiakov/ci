package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("par", flag.ContinueOnError)
	k := fs.Int("k", 0, "number of tasks to execute in parallel")

	if err := fs.Parse(args); err != nil || fs.NArg() > 1 || *k < 1 {
		fmt.Fprintln(stderr, "usage: par [-k k] [file|-]")
		return 2
	}

	r := stdin

	if fs.NArg() == 1 {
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

	maxRunning := runJobs(jobs, *k)

	for _, j := range jobs {
		fmt.Fprintln(stdout, j.name, "done")
	}
	fmt.Fprintf(stdout, "max_running=%d\n", maxRunning)

	return 0
}

type job struct {
	name string
	dur  time.Duration
}

func parseJobs(r io.Reader) ([]job, error) {
	var jobs []job
	sc := bufio.NewScanner(r)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		ms, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		jobs = append(jobs, job{fields[0], time.Duration(ms) * time.Millisecond})
	}

	return jobs, sc.Err()
}

func runJobs(jobs []job, k int) int {
	running := atomic.Int64{}
	wg := sync.WaitGroup{}
	maxRunning := 0
	slots := make(chan struct{}, k)

	for _, j := range jobs {
		slots <- struct{}{}
		maxRunning = max(maxRunning, int(running.Add(1)))

		wg.Go(func() {
			time.Sleep(j.dur)
			running.Add(-1)
			<-slots
		})
	}

	wg.Wait()

	return maxRunning
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
