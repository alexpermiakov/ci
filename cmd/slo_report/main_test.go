package main

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	// a: 4 requests, one 5xx -> 25%, p50 = 2nd fastest (20), p99 = 4th (40)
	// b: 404 is not an error -> 0%
	// c: one 503 -> 100%; sorted first
	// malformed: bad JSON, missing dur_ms, dur_ms over the max; the blank line is skipped
	const input = `{"service":"a","status":200,"dur_ms":10}
{"service":"a","status":500,"dur_ms":30}
{"service":"b","status":200,"dur_ms":5}
not json
{"service":"a","status":200,"dur_ms":20}

{"service":"c","status":200}
{"service":"b","status":404,"dur_ms":7}
{"service":"c","status":503,"dur_ms":100}
{"service":"c","status":200,"dur_ms":60001}
  {"service":"a","status":200,"dur_ms":40}
`
	const want = `service    requests  errors  err_pct  p50_ms  p99_ms
c          1         1       100.00   100     100
a          4         1       25.00    20      40
b          2         0       0.00     5       7
malformed  3
`

	path := filepath.Join(t.TempDir(), "access.jsonl")
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	// With all CPUs the ~500-byte file is cut into more ranges than it has
	// lines, so splitPoints must not lose or double-count a line.
	for _, cores := range []int{1, runtime.NumCPU()} {
		t.Run(fmt.Sprintf("cores=%d", cores), func(t *testing.T) {
			prev := runtime.GOMAXPROCS(cores)
			defer runtime.GOMAXPROCS(prev)

			var stdout, stderr strings.Builder
			if code := run([]string{path}, nil, &stdout, &stderr); code != 0 {
				t.Fatalf("run returned %d, stderr: %s", code, stderr.String())
			}
			if got := stdout.String(); got != want {
				t.Errorf("output mismatch\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func BenchmarkRun(b *testing.B) {
	path := filepath.Join(b.TempDir(), "access.jsonl")
	size := writeLog(b, path, 200_000)

	for _, cores := range []int{1, runtime.NumCPU()} {
		b.Run(fmt.Sprintf("cores=%d", cores), func(b *testing.B) {
			prev := runtime.GOMAXPROCS(cores)
			defer runtime.GOMAXPROCS(prev)

			b.SetBytes(size) // makes the output show MB/s
			for b.Loop() {
				if code := run([]string{path}, nil, io.Discard, io.Discard); code != 0 {
					b.Fatalf("run returned %d", code)
				}
			}
		})
	}
}

func writeLog(b *testing.B, path string, n int) int64 {
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()

	services := []struct {
		name, pod string
		endpoints []string // "METHOD path", the path has one %d for an id
	}{
		{"checkout", "checkout-7d9f8b6c5", []string{"GET /api/v1/cart/%d", "POST /api/v1/cart/%d/items", "POST /api/v1/checkout/%d/confirm"}},
		{"payments", "payments-5c8d7f9b4", []string{"POST /api/v1/payments/%d/charge", "GET /api/v1/payments/%d"}},
		{"catalog", "catalog-6f4b9c7d8", []string{"GET /api/v1/products/%d", "GET /api/v1/categories/%d/products?limit=50"}},
		{"search", "search-8b7c6d5f4", []string{"GET /api/v1/search?q=wireless+headphones&page=%d"}},
		{"auth", "auth-9d8e7f6a5", []string{"POST /api/v1/sessions/%d/refresh", "GET /api/v1/users/%d/profile"}},
	}
	podSuffixes := []string{"x2k4p", "9qzlm", "b7tnc"}
	regions := []string{"eu-west-1", "us-east-1"}
	userAgents := []string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
		"okhttp/4.12.0",
		"Go-http-client/2.0",
	}
	const lineFmt = `{"ts":"%s","level":"%s","service":"%s","pod":"%s-%s","region":"%s",` +
		`"method":"%s","path":"%s","status":%d,"dur_ms":%d,"bytes_in":%d,"bytes_out":%d,` +
		`"client_ip":"10.%d.%d.%d","user_agent":"%s","user_id":"u_%d",` +
		`"trace_id":"%016x%016x","span_id":"%016x"}` + "\n"

	start := time.Date(2026, 11, 25, 13, 0, 0, 0, time.UTC)
	rng := rand.New(rand.NewPCG(1, 2)) // fixed seed: the same file every time

	w := bufio.NewWriter(f)
	for i := range n {
		svc := services[rng.IntN(len(services))]
		method, pathFmt, _ := strings.Cut(svc.endpoints[rng.IntN(len(svc.endpoints))], " ")

		// about 2% server errors, 6% client errors, the rest success
		status, level := 200, "info"
		switch r := rng.IntN(100); {
		case r < 2:
			status, level = []int{500, 502, 503, 504}[rng.IntN(4)], "error"
		case r < 8:
			status, level = []int{400, 401, 404, 429}[rng.IntN(4)], "warn"
		case method == "POST":
			status = 201
		}

		// mostly tens of milliseconds, with a rare slow request of 1-10 s
		dur := int(rng.ExpFloat64() * 80)
		if rng.IntN(200) == 0 {
			dur += 1000 + rng.IntN(9000)
		}

		bytesIn := 0
		if method == "POST" {
			bytesIn = 100 + rng.IntN(4000)
		}

		fmt.Fprintf(w, lineFmt,
			start.Add(time.Duration(i)*2*time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			level, svc.name, svc.pod, podSuffixes[rng.IntN(len(podSuffixes))], regions[rng.IntN(len(regions))],
			method, fmt.Sprintf(pathFmt, rng.IntN(1_000_000)), status, dur, bytesIn, 200+rng.IntN(20_000),
			rng.IntN(256), rng.IntN(256), rng.IntN(256), userAgents[rng.IntN(len(userAgents))], rng.IntN(100_000),
			rng.Uint64(), rng.Uint64(), rng.Uint64())
	}
	if err := w.Flush(); err != nil {
		b.Fatal(err)
	}

	fi, err := f.Stat()
	if err != nil {
		b.Fatal(err)
	}
	return fi.Size()
}
