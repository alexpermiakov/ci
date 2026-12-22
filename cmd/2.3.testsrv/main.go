package main

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"
)

const addr = "127.0.0.1:8099"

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

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status/{code}", statusHandler)
	mux.HandleFunc("GET /delay/{ms}", delayHandler)
	mux.HandleFunc("GET /hang", hangHandler)

	fmt.Printf("Listening on %s...\n", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
