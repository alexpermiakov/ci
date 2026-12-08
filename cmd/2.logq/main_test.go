package main

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sample = `{"level":"INFO","msg":"a"}
{"level":"ERROR","msg":"b"}
not json
{"level":"error","msg":"c"}
`

func TestRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	if err := os.WriteFile(path, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string // substring; empty means stderr must be empty
	}{
		{
			name:       "stdin, case-insensitive match",
			args:       []string{"-level", "ERROR"},
			wantStdout: "{\"level\":\"ERROR\",\"msg\":\"b\"}\n{\"level\":\"error\",\"msg\":\"c\"}\n",
		},
		{
			name:       "dash reads stdin",
			args:       []string{"-level", "info", "-"},
			wantStdout: "{\"level\":\"INFO\",\"msg\":\"a\"}\n",
		},
		{
			name:       "file argument",
			args:       []string{"-level", "info", path},
			wantStdout: "{\"level\":\"INFO\",\"msg\":\"a\"}\n",
		},
		{
			name: "no matches",
			args: []string{"-level", "debug"},
		},
		{
			name:     "help",
			args:     []string{"-h"},
			wantCode: 2,
		},
		{
			name:     "unknown flag",
			args:     []string{"-bogus"},
			wantCode: 2,
		},
		{
			name:       "too many args",
			args:       []string{"a", "b"},
			wantCode:   2,
			wantStderr: "usage: logq",
		},
		{
			name:       "missing file",
			args:       []string{filepath.Join(t.TempDir(), "nope.log")},
			wantCode:   1,
			wantStderr: "no such file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr strings.Builder

			code := run(tt.args, strings.NewReader(sample), &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if got := stdout.String(); got != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", got, tt.wantStdout)
			}
			if tt.wantStderr == "" && stderr.Len() > 0 {
				t.Errorf("unexpected stderr: %q", stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

// ./bench.sh Filter/small
var inputs = []struct {
	name string
	size int64
}{
	{"small=1MiB", 1 << 20},
	{"medium=100MiB", 100 << 20},
	{"large=10GiB", 10 << 30},
}

func BenchmarkFilter(b *testing.B) {
	for _, input := range inputs {
		b.Run(input.name, func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "app.log")
			size := generateLog(b, path, input.size)

			file, err := os.Open(path)
			if err != nil {
				b.Fatal(err)
			}
			defer file.Close()

			b.SetBytes(size) // enables the MB/s column

			for b.Loop() {
				if _, err := file.Seek(0, io.SeekStart); err != nil {
					b.Fatal(err)
				}
				if err := filterByFlag(file, io.Discard, "ERROR"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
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
