package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestParseJobs(t *testing.T) {
	const ms = time.Millisecond

	tests := []struct {
		name string
		in   string
		want []job
	}{
		{"empty input", "", nil},
		{"keeps input order", "b 300\na 100\n", []job{{"b", 300 * ms}, {"a", 100 * ms}}},
		{"blank lines and extra spaces", "\n  a   100  \n \t\nb 200", []job{{"a", 100 * ms}, {"b", 200 * ms}}},
		{"non-numeric duration skipped", "a x\nb 200\n", []job{{"b", 200 * ms}}},
		{"wrong field count skipped", "oops\na 100 extra\nb 200\n", []job{{"b", 200 * ms}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseJobs(strings.NewReader(tt.in))
			if err != nil {
				t.Fatalf("parseJobs(%q) error: %v", tt.in, err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("parseJobs(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestRunJobs(t *testing.T) {
	const ms = time.Millisecond

	tests := []struct {
		name        string
		durs        []time.Duration
		k           int
		wantMax     int
		wantElapsed time.Duration
	}{
		{"no jobs", nil, 2, 0, 0},
		{"sequential", []time.Duration{300 * ms, 300 * ms, 300 * ms}, 1, 1, 900 * ms},
		{"k above job count", []time.Duration{300 * ms, 300 * ms}, 5, 2, 300 * ms},
		{"freed slot is reused", []time.Duration{300 * ms, 100 * ms, 100 * ms, 100 * ms}, 2, 2, 300 * ms},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var jobs []job
				var wantResults []string
				for i, d := range tt.durs {
					name := strconv.Itoa(i)
					jobs = append(jobs, job{name, d})
					wantResults = append(wantResults, name+" done")
				}

				start := time.Now()
				gotResults, gotMax := runJobs(jobs, tt.k)
				elapsed := time.Since(start)

				if !slices.Equal(gotResults, wantResults) {
					t.Errorf("results = %q, want %q", gotResults, wantResults)
				}
				if gotMax != tt.wantMax {
					t.Errorf("max running = %d, want %d", gotMax, tt.wantMax)
				}
				if elapsed != tt.wantElapsed {
					t.Errorf("elapsed = %v, want %v", elapsed, tt.wantElapsed)
				}
			})
		})
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "jobs.txt")
	if err := os.WriteFile(file, []byte("f 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.txt")

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"reads stdin, prints in input order", []string{"-k", "1"}, 0, "b done\na done\nmax_running=1\n", "elapsed="},
		{"reads file arg", []string{"-k", "1", file}, 0, "f done\nmax_running=1\n", "elapsed="},
		{"missing file", []string{"-k", "1", missing}, 1, "", "missing.txt"},
		{"k not set", nil, 2, "", "usage: par"},
		{"too many args", []string{"-k", "1", file, file}, 2, "", "usage: par"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, strings.NewReader("b 2\na 1\n"), &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("run(%q) exit code = %d, want %d", tt.args, code, tt.wantCode)
			}
			if got := stdout.String(); got != tt.wantStdout {
				t.Errorf("run(%q) stdout = %q, want %q", tt.args, got, tt.wantStdout)
			}
			gotErr := stderr.String()
			if (tt.wantStderr == "") != (gotErr == "") || !strings.Contains(gotErr, tt.wantStderr) {
				t.Errorf("run(%q) stderr = %q, want %q", tt.args, gotErr, tt.wantStderr)
			}
		})
	}
}
