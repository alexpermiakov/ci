// shortener: a minimal in-memory URL shortener.

// Try it:
//
//	go run ./cmd/shortener
//	curl -i localhost:8080/urls
//	curl -i -X POST localhost:8080/urls -d '{"code":"go","url":"https://go.dev"}'
//	curl -i localhost:8080/urls/go
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const addr = ":8080"

// Server timeouts. The zero value of http.Server has NO timeouts, so one
// client can hold a connection (and its goroutine) open forever.
const (
	// Slowloris defense: a client must finish sending headers within this time.
	readHeaderTimeout = 5 * time.Second
	// Whole request, headers + body.
	readTimeout = 10 * time.Second
	// From end of reading the request headers to end of writing the response,
	// which includes handler run time.
	writeTimeout = 10 * time.Second
	// How long an idle keep-alive connection is kept between requests.
	idleTimeout = 60 * time.Second
	// How long in-flight requests get to finish after Ctrl-C / SIGTERM.
	shutdownTimeout = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	if err := run(logger); err != nil {
		logger.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store := newStore()
	store.add("123456", "https://google.com")
	store.add("456789", "https://facebook.com")

	srv := &http.Server{
		Handler:           (&server{store, logger}).routes(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	ln, err := net.Listen("tcp", addr)

	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	errChan := make(chan error, 1)

	go func() {
		errChan <- srv.Serve(ln)
	}()

	logger.Info("Server starting...")

	select {
	case err := <-errChan:
		return err

	case <-ctx.Done():
		logger.Info("shutting down", "reason", ctx.Err())
	}

	logger.Info("Server stopping...")

	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	return srv.Shutdown(shutdownCtx)
}
