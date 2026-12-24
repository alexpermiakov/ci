package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

func TestCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &stat{}
		release := make(chan struct{})

		h := s.count(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-release
		}))

		for range 3 {
			go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		}

		synctest.Wait()

		if got := s.inflight.Load(); got != 3 {
			t.Errorf("inflight got %d, want 3", got)
		}

		close(release)
		synctest.Wait()

		if got := s.inflight.Load(); got != 0 {
			t.Errorf("inflight after requests = %d, want 0", got)
		}
		if got := s.maxInflight.Load(); got != 3 {
			t.Errorf("maxInflight = %d, want 3", got)
		}
		if got := s.requests.Load(); got != 3 {
			t.Errorf("requests = %d, want 3", got)
		}
	})
}

func TestStatusHandler(t *testing.T) {
	for code, want := range map[string]int{"503": 503, "600": 400, "abc": 400} {
		r := httptest.NewRequest("GET", "/status/"+code, nil)
		r.SetPathValue("code", code)
		w := httptest.NewRecorder()
		statusHandler(w, r)

		if w.Code != want {
			t.Errorf("code %q: got %d, want %d", code, w.Code, want)
		}
	}
}

func TestDelayHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := httptest.NewRequest("GET", "/delay/5000", nil)
		r.SetPathValue("ms", "5000")
		w := httptest.NewRecorder()

		start := time.Now()
		delayHandler(w, r)

		if got := time.Since(start); got != 5*time.Second {
			t.Errorf("handler took %v, want 5s", got)
		}
		if got := w.Body.String(); got != "ok\n" {
			t.Errorf("body = %q, want %q", got, "ok\n")
		}
	})
}

func TestHangHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()

		start := time.Now()
		hangHandler(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "/hang", nil))

		if got := time.Since(start); got != time.Hour {
			t.Errorf("handler returned after %v, want it to hang until the context ends at 1h", got)
		}
	})
}

func TestStatHandler(t *testing.T) {
	s := &stat{}
	s.inflight.Store(1)
	s.maxInflight.Store(2)
	s.requests.Store(3)
	w := httptest.NewRecorder()

	s.statHandler(w, httptest.NewRequest("GET", "/stat", nil))

	want := "inflight=1 max_inflight=2 requests=3\n"
	if got := w.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestRoutes(t *testing.T) {
	s := &stat{}
	h := s.routes()
	get := func(path string) *httptest.ResponseRecorder {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, "GET", path, nil))
		return w
	}

	for path, want := range map[string]int{
		"/status/418": 418,
		"/delay/0":    200,
		"/hang":       200,
		"/nope":       404,
	} {
		if got := get(path).Code; got != want {
			t.Errorf("GET %s = %d, want %d", path, got, want)
		}
	}

	want := "inflight=0 max_inflight=1 requests=3\n"
	if got := get("/stat").Body.String(); got != want {
		t.Errorf("GET /stat = %q, want %q", got, want)
	}
}

func TestRun(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	errChan := make(chan error, 1)
	go func() { errChan <- run(addr) }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get("http://" + addr + "/stat")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-errChan:
		if err != nil {
			t.Errorf("run returned %v, want nil after SIGTERM", err)
		}
	case <-time.After(shutdownTimeout + 2*time.Second):
		t.Fatal("run did not return after SIGTERM")
	}
}
