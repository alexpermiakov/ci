package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const writeBufSize = 64 << 10 // ~13% faster than bufio's 4 KB default; bigger gave nothing (BenchmarkToJSONL)

func toJSONL(path string) error {
	return toJSONLSize(path, writeBufSize)
}

func toJSONLSize(path string, bufSize int) (err error) {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	t, err := dec.Token()

	if err != nil {
		return fmt.Errorf("reading start of %s: %w", path, err)
	}
	if t != json.Delim('[') {
		return fmt.Errorf("%s: expected a JSON array, got %v", path, t)
	}

	out := strings.TrimSuffix(path, filepath.Ext(path)) + ".jsonl"
	w, err := os.CreateTemp(filepath.Dir(out), filepath.Base(out)+".tmp-*")
	if err != nil {
		return err
	}

	defer func() {
		if cerr := w.Close(); cerr != nil && err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(w.Name(), out)
		}
		if err != nil {
			os.Remove(w.Name())
		}
	}()

	bw := bufio.NewWriterSize(w, bufSize)
	enc := json.NewEncoder(bw)
	enc.SetEscapeHTML(false)

	var buf json.RawMessage
	for i := 0; dec.More(); i++ {
		if err := dec.Decode(&buf); err != nil {
			return fmt.Errorf("decoding element %d: %w", i, err)
		}

		if err := enc.Encode(buf); err != nil {
			return fmt.Errorf("writing element %d: %w", i, err)
		}
	}

	t, err = dec.Token()
	if err != nil {
		return fmt.Errorf("unterminated JSON array: %w", err)
	}
	if t != json.Delim(']') {
		return fmt.Errorf("expected ']' at end of array, got %v", t)
	}

	if t, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err != nil {
			return fmt.Errorf("after closing ']': %w", err)
		}
		return fmt.Errorf("unexpected data after closing ']': %v", t)
	}

	if err := bw.Flush(); err != nil {
		return err
	}
	// CreateTemp makes the file 0600 and Rename keeps it, so we put it back to 644
	return w.Chmod(0o644)
}

func main() {
	if err := toJSONL("items.json"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
