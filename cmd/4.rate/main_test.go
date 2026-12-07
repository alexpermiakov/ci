package main

import (
	"bufio"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func deref(m map[string]*stat) map[string]stat {
	out := make(map[string]stat, len(m))
	for k, v := range m {
		out[k] = *v
	}
	return out
}

func TestSummarize(t *testing.T) {
	tests := []struct {
		name          string
		in            string
		wantStat      map[string]stat
		wantMalformed int
	}{
		{"empty input", "", map[string]stat{}, 0},
		{"whitespace only", "   ", map[string]stat{}, 0},
		{"blank lines are skipped, not malformed", "\n\n  \n\t\n", map[string]stat{}, 0},

		{"single success", "api 200\n", map[string]stat{"api": {1, 0}}, 0},
		{"single server error", "api 503\n", map[string]stat{"api": {1, 1}}, 0},
		{"no trailing newline", "api 200", map[string]stat{"api": {1, 0}}, 0},
		{"CRLF line endings", "api 200\r\napi 500\r\n", map[string]stat{"api": {2, 1}}, 0},
		{"tabs and extra spaces", "  api\t\t200   \n", map[string]stat{"api": {1, 0}}, 0},
		{"service names are case-sensitive", "api 200\nAPI 200\n", map[string]stat{"api": {1, 0}, "API": {1, 0}}, 0},

		{
			"multiple services aggregated",
			"api 200\nauth 500\napi 502\napi 404\nauth 200\n",
			map[string]stat{"api": {3, 1}, "auth": {2, 1}},
			0,
		},
		{
			"blank lines between records",
			"api 200\n\n\napi 500\n",
			map[string]stat{"api": {2, 1}},
			0,
		},

		// Status-code boundaries.
		{"100 is the lowest valid", "api 100\n", map[string]stat{"api": {1, 0}}, 0},
		{"499 is not an error", "api 499\n", map[string]stat{"api": {1, 0}}, 0},
		{"500 is an error", "api 500\n", map[string]stat{"api": {1, 1}}, 0},
		{"599 is the highest valid", "api 599\n", map[string]stat{"api": {1, 1}}, 0},
		{"600 is out of range", "api 600\n", map[string]stat{}, 1},
		{"099 is out of range", "api 099\n", map[string]stat{}, 1},

		// Malformed lines.
		{"missing status", "api\n", map[string]stat{}, 1},
		{"too many fields", "api 200 extra\n", map[string]stat{}, 1},
		{"status too short", "api 20\n", map[string]stat{}, 1},
		{"status too long", "api 2000\n", map[string]stat{}, 1},
		{"non-numeric status", "api abc\n", map[string]stat{}, 1},
		{"partly numeric status", "api 2x0\n", map[string]stat{}, 1},
		{"signed status", "api +20\napi -10\n", map[string]stat{}, 2},
		{
			"malformed lines do not affect valid ones",
			"api 200\ngarbage\napi 500\napi 9999\nauth 201\n",
			map[string]stat{"api": {2, 1}, "auth": {1, 0}},
			2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stats, malformed, err := summarize(strings.NewReader(tt.in))
			if err != nil {
				t.Fatalf("summarize(%q) unexpected error: %v", tt.in, err)
			}

			got := deref(stats)
			if !maps.Equal(got, tt.wantStat) {
				t.Errorf("summarize(%q) stats = %v, want %v", tt.in, got, tt.wantStat)
			}
			if malformed != tt.wantMalformed {
				t.Errorf("summarize(%q) malformed = %d, want %d", tt.in, malformed, tt.wantMalformed)
			}
		})
	}
}

func TestSummarizeLongLine(t *testing.T) {

	ok := strings.Repeat("x", 900_000) + "\napi 200\n"
	stats, malformed, err := summarize(strings.NewReader(ok))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, want := deref(stats), (map[string]stat{"api": {1, 0}}); !maps.Equal(got, want) {
		t.Errorf("stats = %v, want %v", got, want)
	}
	if malformed != 1 {
		t.Errorf("malformed = %d, want 1", malformed)
	}

	tooLong := strings.Repeat("x", 1_000_001) + "\n"
	if _, _, err := summarize(strings.NewReader(tooLong)); !errors.Is(err, bufio.ErrTooLong) {
		t.Errorf("err = %v, want %v", err, bufio.ErrTooLong)
	}
}

func TestSummarizeReaderError(t *testing.T) {
	boom := errors.New("boom")
	stats, malformed, err := summarize(iotest.ErrReader(boom))
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if stats != nil || malformed != 0 {
		t.Errorf("on error got stats=%v malformed=%d, want nil, 0", stats, malformed)
	}
}

func TestWriteReport(t *testing.T) {
	tests := []struct {
		name      string
		stats     map[string]*stat
		malformed int
		want      string
	}{
		{
			"no services",
			map[string]*stat{},
			0,
			"service\trequests\terrors\terr_cnt\n\nmalformed 0\n",
		},
		{
			"single service",
			map[string]*stat{"api": {4, 1}},
			3,
			"service\trequests\terrors\terr_cnt\n" +
				"api\t4\t1\t25.00\n" +
				"\nmalformed 3\n",
		},
		{
			"sorted by error rate desc, then name asc",
			map[string]*stat{
				"zeta":  {4, 0}, // 0%
				"beta":  {4, 2}, // 50%
				"alpha": {2, 1}, // 50%, ties with beta -> name order
				"gamma": {3, 3}, // 100%
				"delta": {4, 1}, // 25%
			},
			0,
			"service\trequests\terrors\terr_cnt\n" +
				"gamma\t3\t3\t100.00\n" +
				"alpha\t2\t1\t50.00\n" +
				"beta\t4\t2\t50.00\n" +
				"delta\t4\t1\t25.00\n" +
				"zeta\t4\t0\t0.00\n" +
				"\nmalformed 0\n",
		},
		{
			"percentage rounding",
			map[string]*stat{"api": {3, 1}},
			0,
			"service\trequests\terrors\terr_cnt\n" +
				"api\t3\t1\t33.33\n" +
				"\nmalformed 0\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sb strings.Builder
			if err := writeReport(&sb, tt.stats, tt.malformed); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := sb.String(); got != tt.want {
				t.Errorf("report mismatch\ngot:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteReportWriterError(t *testing.T) {
	boom := errors.New("boom")
	err := writeReport(errWriter{boom}, map[string]*stat{"api": {1, 0}}, 0)
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
}

func TestRun(t *testing.T) {
	const input = "api 200\napi 500\nbad line\n"
	const report = "service\trequests\terrors\terr_cnt\n" +
		"api\t2\t1\t50.00\n" +
		"\nmalformed 1\n"

	file := filepath.Join(t.TempDir(), "log.txt")
	if err := os.WriteFile(file, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		args       []string
		stdin      string
		wantCode   int
		wantStdout string
		wantStderr string // substring; "" means stderr must be empty
	}{
		{"reads stdin with no args", nil, input, 0, report, ""},
		{"reads stdin with dash", []string{"-"}, input, 0, report, ""},
		{"reads file", []string{file}, "ignored 200\n", 0, report, ""},
		{"too many args", []string{"a", "b"}, "", 2, "", "usage: rate"},
		{"missing file", []string{filepath.Join(t.TempDir(), "nope")}, "", 1, "", "no such file"},
		{"line too long", nil, strings.Repeat("x", 1_000_001), 1, "", bufio.ErrTooLong.Error()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run(tt.args, strings.NewReader(tt.stdin), &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if got := stdout.String(); got != tt.wantStdout {
				t.Errorf("stdout mismatch\ngot:\n%s\nwant:\n%s", got, tt.wantStdout)
			}
			gotErr := stderr.String()
			if tt.wantStderr == "" && gotErr != "" {
				t.Errorf("stderr = %q, want empty", gotErr)
			}
			if tt.wantStderr != "" && !strings.Contains(gotErr, tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", gotErr, tt.wantStderr)
			}
		})
	}
}
