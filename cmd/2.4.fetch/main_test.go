package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetch(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		timeout    time.Duration
		wantStatus int
		wantSize   int64
		wantErr    error
	}{
		{
			name:       "ok",
			handler:    func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hello") },
			timeout:    5 * time.Second,
			wantStatus: http.StatusOK,
			wantSize:   5,
		},
		{
			name: "404 is not an error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				io.WriteString(w, "nope")
			},
			timeout:    5 * time.Second,
			wantStatus: http.StatusNotFound,
			wantSize:   4,
		},
		{
			name:    "timeout waiting for headers",
			handler: func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() },
			timeout: 50 * time.Millisecond,
			wantErr: context.DeadlineExceeded,
		},
		{
			name: "timeout reading body",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, "partial")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			},
			timeout: 50 * time.Millisecond,
			wantErr: context.DeadlineExceeded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()

			ctx, cancel := context.WithTimeout(context.Background(), tt.timeout)
			defer cancel()

			status, size, err := fetch(ctx, srv.Client(), srv.URL)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if status != tt.wantStatus || size != tt.wantSize {
				t.Errorf("got %d %d, want %d %d", status, size, tt.wantStatus, tt.wantSize)
			}
		})
	}
}
