package main

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

const addr = "127.0.0.1:8099"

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
	code := r.PathValue("code")
	codeInt, err := strconv.Atoi(code)

	if err != nil || codeInt < 100 || codeInt > 599 {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte("error"))
		return
	}

	w.WriteHeader(codeInt)
	w.Write([]byte("status " + code + "\n"))
}

func delayHandler(w http.ResponseWriter, r *http.Request) {
	delay := r.PathValue("ms")
	delayInt, err := strconv.Atoi(delay)

	if err != nil || delayInt < 0 {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte("error"))
		return
	}

	time.Sleep(time.Duration(delayInt) * time.Millisecond)
	w.Write([]byte("ok\n"))
}

func hangHandler(w http.ResponseWriter, r *http.Request) {
	<-r.Context().Done()
}

func (s *stat) statHandler(w http.ResponseWriter, r *http.Request) {
	res := fmt.Sprintf("inflight=%d max_inflight=%d requests=%d\n",
		s.inflight.Load(), s.maxInflight.Load(), s.requests.Load())
	w.Write([]byte(res))
}

func main() {
	s := &stat{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status/{code}", statusHandler)
	mux.HandleFunc("GET /delay/{ms}", delayHandler)
	mux.HandleFunc("GET /hang", hangHandler)
	mux.HandleFunc("GET /stat", s.statHandler)

	fmt.Printf("Listening on %s...\n", addr)
	log.Fatal(http.ListenAndServe(addr, s.count(mux)))
}
