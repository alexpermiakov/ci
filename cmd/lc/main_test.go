package main

import (
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkCount(b *testing.B) {
	path := filepath.Join(b.TempDir(), "app.log")
	f, err := os.Create(path)

	if err != nil {
		b.Fatal(err)
	}

	defer f.Close()

	size, total := 0, 10<<30
	rg := rand.New(rand.NewPCG(1, 2))

	for size < total {
		n := rg.IntN(1 << 20)
		f.WriteString(strings.Repeat("x", n) + "\n")
		size += n + 1
	}

	for b.Loop() {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			b.Fatal(err)
		}

		_, _, _, err := count(f)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestCount(t *testing.T) {
	tests := []struct {
		name                  string
		in                    string
		lines, blank, longest int
	}{
		{"empty", "", 0, 0, 0},
		{"crlf", "bbbb\r\nc\r\n", 2, 0, 4},
		{"no trailing newline", "a\n\n   \nbb\r\nccc", 5, 2, 3},
		{"only newlines", "\n\n", 2, 2, 0},
		{"whitespace only", " \t \n", 1, 1, 3},
		{"long line", strings.Repeat("x", 500_000), 1, 0, 500_000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, blank, longest, err := count(strings.NewReader(tt.in))
			if err != nil {
				t.Fatalf("count() error = %v", err)
			}
			if lines != tt.lines || blank != tt.blank || longest != tt.longest {
				t.Errorf("count() = (%d, %d, %d), want (%d, %d, %d)",
					lines, blank, longest, tt.lines, tt.blank, tt.longest)
			}
		})
	}
}
