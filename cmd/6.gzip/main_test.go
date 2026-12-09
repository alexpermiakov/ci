package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestGzipFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	want := []byte("line one\nline two\n")

	if err := os.WriteFile(path, want, 0644); err != nil {
		t.Fatal(err)
	}

	if err := gzipFile(path); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(path + ".gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()

	if got, err := io.ReadAll(zr); !bytes.Equal(got, want) {
		if err != nil {
			t.Fatal(err)
		}
		t.Errorf("got %s, want %s", got, want)
	}
}
