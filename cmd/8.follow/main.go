package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// follow FILE should behave like tail -n 0 -F FILE

// in linux tail (-f vs -F across a log rotation)
// -f kept reading the old file (now named app.log.1)
// and silently missed everything written to the new app.log.
// That's how tailing breaks after log rotation in production.

// -F noticed that the name now pointed to a different file,
// reopened it, and kept going.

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

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
