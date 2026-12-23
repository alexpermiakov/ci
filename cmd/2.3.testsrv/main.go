package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
)

// How long in-flight requests get to finish after Ctrl-C / SIGTERM.
const shutdownTimeout = 3 * time.Second

type stat struct {
	inflight    atomic.Int64
	maxInflight atomic.Int64
	requests    atomic.Int64
}

func (s *stat) count(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requests.Add(1)
		cur := s.inflight.Add(1)
		defer s.inflight.Add(-1)

		for {
			m := s.maxInflight.Load()
			if cur <= m || s.maxInflight.CompareAndSwap(m, cur) {
				break
			}
		}

		next.ServeHTTP(w, r)
	})
}

func statusHandler(w http.ResponseWriter, r *http.Request) {
	code, err := strconv.Atoi(r.PathValue("code"))

	if err != nil || code < 200 || code > 599 {
		http.Error(w, "invalid status code: want 200-599", http.StatusBadRequest)
		return
	}

	w.WriteHeader(code)
	fmt.Fprintf(w, "status %d\n", code)
}

func delayHandler(w http.ResponseWriter, r *http.Request) {
	ms, err := strconv.Atoi(r.PathValue("ms"))
	if err != nil || ms < 0 {
		http.Error(w, "invalid delay: want non-negative milliseconds", http.StatusBadRequest)
		return
	}

	select {
	case <-time.After(time.Duration(ms) * time.Millisecond):
		fmt.Fprintln(w, "ok")
	case <-r.Context().Done():
	}
}

func hangHandler(w http.ResponseWriter, r *http.Request) {
	<-r.Context().Done()
}

func (s *stat) statHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "inflight=%d max_inflight=%d requests=%d\n",
		s.inflight.Load(), s.maxInflight.Load(), s.requests.Load())
}

func (s *stat) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /status/{code}", s.count(http.HandlerFunc(statusHandler)))
	mux.Handle("GET /delay/{ms}", s.count(http.HandlerFunc(delayHandler)))
	mux.Handle("GET /hang", s.count(http.HandlerFunc(hangHandler)))
	mux.HandleFunc("GET /stat", s.statHandler)
	return mux
}

func run(addr string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Printf("listening on %s", ln.Addr())

	s := &stat{}
	srv := &http.Server{Handler: s.routes()}

	errChan := make(chan error, 1)
	go func() {
		errChan <- srv.Serve(ln)
	}()

	select {
	case err := <-errChan:
		return err
	case <-ctx.Done():
	}

	stop() // a second Ctrl-C now kills the process immediately
	log.Print("shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	err = srv.Shutdown(shutdownCtx)
	if errors.Is(err, context.DeadlineExceeded) {
		log.Print("shutdown timed out, closing remaining connections")
		return srv.Close()
	}
	return err
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8099", "address to listen on")
	flag.Parse()

	if err := run(*addr); err != nil {
		log.Fatal(err)
	}
}
