package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
)

// printf 'a\n\n   \nbb\r\nccc' | lc -                      # lines=5 blank=2 longest=3
// printf '' | lc -                                          # lines=0 blank=0 longest=0
// head -c 500000 /dev/zero | tr '\0' x | lc -               # lines=1 blank=0 longest=500000
// head -c 2000000 /dev/zero | tr '\0' x | lc -; echo $?     # error on stderr, then 1

func openInput(name string) (io.Reader, func() error, error) {
	if name == "" || name == "-" {
		return os.Stdin, func() error { return nil }, nil
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, nil, err
	}

	return f, f.Close, nil
}

func count(r io.Reader) (lines, blank, longest int, err error) {
	const maxLine = 2 << 20
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxLine)

	for sc.Scan() {
		line := sc.Bytes()
		lines++
		longest = max(longest, len(line))

		if len(bytes.TrimSpace(line)) == 0 {
			blank++
		}
	}

	if err := sc.Err(); err != nil {
		return 0, 0, 0, fmt.Errorf("line %d: %w", lines+1, err)
	}

	return lines, blank, longest, nil
}

func main() {
	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: lc [file|-]")
		os.Exit(2)
	}

	name := ""
	if len(os.Args) == 2 {
		name = os.Args[1]
	}

	r, closeInput, err := openInput(name)

	if err != nil {
		log.Fatal(err)
	}
	defer closeInput()

	lines, blank, longest, err := count(r)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lc:", err)
		os.Exit(1)
	}

	fmt.Printf("lines=%d blank=%d longest=%d\n", lines, blank, longest)
}
