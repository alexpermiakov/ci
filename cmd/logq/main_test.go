package main

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// go test -run '^$' -bench 'Parse/small' -benchmem ./cmd/logq
var inputs = []struct {
	name string
	size int64
}{
	{"small=1MiB", 1 << 20},
	{"medium=100MiB", 100 << 20},
	{"large=10GiB", 10 << 30},
}

var parsers = []struct {
	name string
	fn   func(io.Reader, string) error
}{
	{"EncodeDecode", ParseViaEncodeDecode},
	{"RawMessage", ParseViaRawMessage},
	{"ReadBytes", ParseViaReadBytes},
}

func BenchmarkParse(b *testing.B) {
	for _, input := range inputs {
		b.Run(input.name, func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "app.log")
			size := generateLog(b, path, input.size)

			for _, parser := range parsers {
				b.Run(parser.name, func(b *testing.B) {
					benchmarkParser(b, parser.fn, path, size)
				})
			}
		})
	}
}

func benchmarkParser(b *testing.B, parse func(io.Reader, string) error, path string, size int64) {
	file, err := os.Open(path)
	if err != nil {
		b.Fatal(err)
	}
	defer file.Close()

	discardStdout(b)
	b.SetBytes(size) // enables the MB/s column

	for b.Loop() {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			b.Fatal(err)
		}
		if err := parse(file, "ERROR"); err != nil {
			b.Fatal(err)
		}
	}
}

func discardStdout(b *testing.B) {
	b.Helper()

	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}

	original := os.Stdout
	os.Stdout = devNull

	b.Cleanup(func() {
		os.Stdout = original
		devNull.Close()
	})
}

func generateLog(b *testing.B, path string, target int64) int64 {
	b.Helper()

	file, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	defer file.Close()

	w := bufio.NewWriterSize(file, 1<<20)
	rng := rand.New(rand.NewPCG(1, 2))
	methods := []string{"GET", "POST", "PUT", "DELETE"}
	paths := []string{"/urls", "/go", "/healthz", "/api/v1/users/12345"}
	start := time.Date(2026, time.November, 25, 13, 0, 0, 0, time.UTC)

	var size, lines int64
	for size < target {
		level, status := "INFO", 200
		switch n := rng.IntN(100); {
		case n < 5:
			level, status = "ERROR", 500
		case n < 20:
			level, status = "WARN", 404
		}

		n, err := fmt.Fprintf(w,
			`{"time":"%s","level":"%s","msg":"request","method":"%s","path":"%s","status":%d,"dur_ms":%d}`+"\n",
			start.Add(time.Duration(lines)*time.Millisecond).Format(time.RFC3339),
			level,
			methods[rng.IntN(len(methods))],
			paths[rng.IntN(len(paths))],
			status,
			rng.IntN(500),
		)
		if err != nil {
			b.Fatal(err)
		}
		size += int64(n)
		lines++
	}

	if err := w.Flush(); err != nil {
		b.Fatal(err)
	}
	return size
}
