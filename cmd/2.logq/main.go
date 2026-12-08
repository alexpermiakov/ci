package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

type Probe struct {
	Level string `json:"level"`
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("logq", flag.ContinueOnError)
	level := fs.String("level", "", "filter logs by level")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "usage: logq [-level L] [file|-]")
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

	if err := filterByFlag(r, stdout, *level); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func filterByFlag(r io.Reader, w io.Writer, level string) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	bw := bufio.NewWriter(w)

	for sc.Scan() {
		line := sc.Bytes()
		probe := Probe{}

		if err := json.Unmarshal(line, &probe); err != nil {
			continue
		}

		if strings.EqualFold(level, probe.Level) {
			bw.Write(line)
			bw.WriteString("\n")
		}
	}

	if err := sc.Err(); err != nil {
		return err
	}

	return bw.Flush()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
