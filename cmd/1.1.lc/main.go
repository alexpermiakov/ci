package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
)

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: lc [file|-]")
		return 2
	}

	r := stdin
	if len(args) == 1 && args[0] != "-" {
		f, err := os.Open(args[0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()
		r = f
	}

	lines, blank, longest, err := count(r)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	fmt.Fprintf(stdout, "lines = %d, blank = %d, longest = %d\n", lines, blank, longest)

	return 0
}

func count(r io.Reader) (int, int, int, error) {
	lines, blank, longest := 0, 0, 0
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 2<<20)

	for sc.Scan() {
		line := sc.Bytes()
		lines++
		longest = max(longest, len(line))
		if len(bytes.TrimSpace(line)) == 0 {
			blank++
		}
	}

	if err := sc.Err(); err != nil {
		return 0, 0, 0, err
	}

	return lines, blank, longest, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
