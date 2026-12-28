package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWorkerPool(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "hello")
	}))
	defer good.Close()

	bad := httptest.NewServer(nil)
	bad.Close()

	urls := []string{
		bad.URL + "/1", bad.URL + "/2", bad.URL + "/3",
		good.URL + "/1", good.URL + "/2",
	}

	results, err := workerPool(t.Context(), urls, 2)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]result{}
	for _, r := range results {
		got[r.url] = r
	}
	if len(results) != len(urls) || len(got) != len(urls) {
		t.Fatalf("got %d results for %d URLs, want one each: %v", len(results), len(urls), results)
	}

	for _, u := range urls[:3] {
		if got[u].err == nil {
			t.Errorf("%s: want an error, got %+v", u, got[u])
		}
	}
	for _, u := range urls[3:] {
		if r := got[u]; r.err != nil || r.status != http.StatusOK || r.bodySize != len("hello") {
			t.Errorf("%s: got %+v, want status 200 and size 5", u, r)
		}
	}
}
