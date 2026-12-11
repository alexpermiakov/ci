package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: follow [file|-]")
		return 2
	}

	r := stdin

	if len(args) == 1 && args[0] != "-" {
		rf, err := openRotating(args[0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer rf.Close()
		r = rf
	}

	if err := follow(ctx, r, stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func follow(ctx context.Context, r io.Reader, w io.Writer) error {
	br := bufio.NewReader(r)

	for {
		chunk, err := br.ReadSlice('\n')
		if len(chunk) > 0 {
			if _, werr := w.Write(chunk); werr != nil {
				return werr
			}
		}

		switch err {
		case nil, bufio.ErrBufferFull:
			// a full line, or a piece of a line longer than the buffer: keep reading
		case io.EOF:
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(200 * time.Millisecond):
			}
		default:
			return err
		}
	}
}

type RotatingFile struct {
	path string
	file *os.File
}

func openRotating(path string) (*RotatingFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		f.Close()
		return nil, err
	}

	return &RotatingFile{path: path, file: f}, nil
}

func (rf *RotatingFile) Read(buf []byte) (int, error) {
	n, err := rf.file.Read(buf)

	if err != io.EOF || n > 0 {
		return n, err
	}

	rotated, cerr := rf.checkRotation()

	if cerr != nil {
		return 0, cerr
	}

	if !rotated {
		return n, err
	}

	return rf.file.Read(buf)
}

func (rf *RotatingFile) checkRotation() (bool, error) {
	named, err := os.Stat(rf.path)

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	opened, err := rf.file.Stat()
	if err != nil {
		return false, err
	}

	if os.SameFile(named, opened) {
		curPos, err := rf.file.Seek(0, io.SeekCurrent)
		if err != nil {
			return false, err
		}

		if curPos > opened.Size() {
			_, err = rf.file.Seek(0, io.SeekStart)
		}

		return false, err
	}

	f, err := os.Open(rf.path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	rf.file.Close()
	rf.file = f

	return true, nil
}

func (rf *RotatingFile) Close() error {
	return rf.file.Close()
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
