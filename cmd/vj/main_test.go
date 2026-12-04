package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCalcVerdictForLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"valid", `{"service":"cart","status":200,"dur_ms":5,"extra":{"a":[1,2]}}`, "ok"},
		{"missing service", `{"status":200,"dur_ms":5}`, "bad service"},
		{"empty service", `{"service":"","status":200,"dur_ms":5}`, "bad service"},
		{"bad json", `{hello}`, "bad json"},
		{"status as string", `{"service":"cart","status":"500","dur_ms":5}`, "bad json"},
		{"trailing value", `{"service":"cart","status":200,"dur_ms":5}{"x":1}`, "bad json"},
		{"null document", `null`, "bad service"},
		{"bad status < 100", `{"service":"cart","status":10,"dur_ms":5}`, "bad status"},
		{"bad status > 599", `{"service":"cart","status":600,"dur_ms":60}`, "bad status"},
		{"missing dur_ms", `{"service":"cart","status":200}`, "bad dur_ms"},
		{"null dur_ms", `{"service":"cart","status":200,"dur_ms":null}`, "bad dur_ms"},
		{"negative dur_ms", `{"service":"cart","status":200,"dur_ms":-1}`, "bad dur_ms"},
		{"dur_ms > 60000", `{"service":"cart","status":200,"dur_ms":60001}`, "bad dur_ms"},
		{"zero dur_ms", `{"service":"cart","status":200,"dur_ms":0}`, "ok"},
		{"max dur_ms", `{"service":"cart","status":200,"dur_ms":60000}`, "ok"},
		// encoding/json matches keys case-insensitively; this pins that behavior.
		{"capitalized keys match", `{"Service":"cart","STATUS":200,"Dur_Ms":5}`, "bad service"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calcVerdictForLine([]byte(tt.in))
			if got != tt.want {
				t.Errorf("calcVerdictForLine(%s) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCalc(t *testing.T) {
	const (
		okLine  = `{"service":"cart","status":200,"dur_ms":5}`
		badLine = `{"service":"","status":200,"dur_ms":5}`
	)

	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty input", "", ""},
		{"single line", okLine + "\n", "ok\n"},
		{"two lines", okLine + "\n" + badLine + "\n", "ok\nbad service\n"},
		{"no trailing newline", okLine + "\n" + okLine, "ok\nok\n"},
		{"blank lines skipped", "\n" + okLine + "\n\n   \n\t\n" + okLine + "\n", "ok\nok\n"},
		{"CRLF line endings", okLine + "\r\n" + badLine + "\r\n", "ok\nbad service\n"},
		{"blank CRLF line skipped", okLine + "\r\n\r\n" + okLine + "\r\n", "ok\nok\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := calc(strings.NewReader(tt.in), &buf); err != nil {
				t.Fatalf("calc(%q) error: %v", tt.in, err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("calc(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	const (
		okLine  = `{"service":"cart","status":200,"dur_ms":5}`
		badLine = `{"service":"","status":200,"dur_ms":5}`
	)

	dir := t.TempDir()
	file := filepath.Join(dir, "probes.jsonl")
	if err := os.WriteFile(file, []byte(badLine+"\n"+okLine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.jsonl")

	// longLine returns a valid "ok" record exactly size bytes long.
	longLine := func(size int) string {
		const head, tail = `{"service":"cart","status":200,"dur_ms":5,"pad":"`, `"}`
		return head + strings.Repeat("x", size-len(head)-len(tail)) + tail
	}

	tests := []struct {
		name       string
		args       []string
		stdin      string
		wantCode   int
		wantStdout string
		wantStderr string // substring; "" means stderr must be empty
	}{
		{"no args reads stdin", nil, okLine + "\n", 0, "ok\n", ""},
		{"dash reads stdin", []string{"-"}, okLine + "\n", 0, "ok\n", ""},
		{"file arg reads file", []string{file}, okLine + "\n", 0, "bad service\nok\n", ""},
		{"empty stdin", nil, "", 0, "", ""},
		{"missing file", []string{missing}, okLine + "\n", 1, "", "missing.jsonl"},
		{"too many args", []string{file, file}, okLine + "\n", 2, "", "usage: vj"},
		// Over bufio's 64 KiB default: fails unless sc.Buffer raises the limit.
		{"line over 64 KiB", nil, longLine(100*1024) + "\n", 0, "ok\n", ""},
		// Over maxLineSize: exit 1, and the verdict before it is still flushed.
		{"line over max size", nil, okLine + "\n" + longLine(maxLineSize+1) + "\n", 1, "ok\n", "token too long"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, strings.NewReader(tt.stdin), &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("run(%q) exit code = %d, want %d (stderr: %q)", tt.args, code, tt.wantCode, stderr.String())
			}
			if got := stdout.String(); got != tt.wantStdout {
				t.Errorf("run(%q) stdout = %q, want %q", tt.args, got, tt.wantStdout)
			}
			gotErr := stderr.String()
			if tt.wantStderr == "" && gotErr != "" {
				t.Errorf("run(%q) stderr = %q, want empty", tt.args, gotErr)
			}
			if tt.wantStderr != "" && !strings.Contains(gotErr, tt.wantStderr) {
				t.Errorf("run(%q) stderr = %q, want it to contain %q", tt.args, gotErr, tt.wantStderr)
			}
		})
	}
}
