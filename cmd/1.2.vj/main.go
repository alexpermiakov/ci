package main

import (
	"bufio"
	"bytes"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
)

// maxLineSize caps one input line. bufio.Scanner's default is 64 KiB
// (bufio.MaxScanTokenSize); longer lines make Scan fail with bufio.ErrTooLong.
const maxLineSize = 1 << 20

type Probe struct {
	Service string `json:"service"`
	Status  int    `json:"status"`
	DurMs   *int   `json:"dur_ms"`
}

func calc(r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxLineSize)
	bw := bufio.NewWriter(w)

	for sc.Scan() {
		line := sc.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		bw.WriteString(calcVerdictForLine(line))
		bw.WriteByte('\n')
	}

	scanErr := sc.Err()
	flushErr := bw.Flush()
	if scanErr != nil {
		return scanErr
	}
	return flushErr
}

func calcVerdictForLine(line []byte) string {
	probe := Probe{}

	if err := json.Unmarshal(line, &probe); err != nil {
		return "bad json"
	}

	if probe.Service == "" {
		return "bad service"
	}

	if probe.Status < 100 || probe.Status > 599 {
		return "bad status"
	}

	if probe.DurMs == nil || *probe.DurMs < 0 || *probe.DurMs > 60000 {
		return "bad dur_ms"
	}

	return "ok"
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: vj [file|-]")
		return 2
	}

	in := stdin
	if len(args) == 1 && args[0] != "-" {
		f, err := os.Open(args[0])
		if err != nil {
			fmt.Fprintln(stderr, "vj:", err)
			return 1
		}
		defer f.Close()
		in = f
	}

	if err := calc(in, stdout); err != nil {
		fmt.Fprintln(stderr, "vj:", err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
