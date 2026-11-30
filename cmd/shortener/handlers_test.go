package main

import (
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer() *server {
	return &server{newStore(), slog.New(slog.DiscardHandler)}
}

func do(s *server, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	return rec
}

// checkJSONResponse fails the test unless the response has the given status
// and a JSON content type.
func checkJSONResponse(t *testing.T, r *httptest.ResponseRecorder, wantStatus int) {
	t.Helper()
	if r.Code != wantStatus {
		t.Errorf("status = %d, want %d (body: %s)", r.Code, wantStatus, r.Body.String())
	}
	if got := r.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want %q", got, "application/json")
	}
}

// checkRedirect fails the test unless the response is a 302 Found pointing
// at wantLocation.
func checkRedirect(t *testing.T, r *httptest.ResponseRecorder, wantLocation string) {
	t.Helper()
	if r.Code != http.StatusFound {
		t.Errorf("status = %d, want %d (body: %s)", r.Code, http.StatusFound, r.Body.String())
	}
	if got := r.Header().Get("Location"); got != wantLocation {
		t.Errorf("Location = %q, want %q", got, wantLocation)
	}
}

// decodeJSON decodes the response body into T, failing the test on any
// decode error or on fields T doesn't know about.
func decodeJSON[T any](t *testing.T, r *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode body %q: %v", r.Body.String(), err)
	}
	return v
}

func TestCreateURL_Success(t *testing.T) {
	s := newTestServer()

	r := do(s, http.MethodPost, "/urls", `{"code": "go", "url": "https://go.dev"}`)

	checkJSONResponse(t, r, http.StatusCreated)
	if got, want := r.Header().Get("Location"), "/urls/go"; got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
	want := link{Code: "go", URL: "https://go.dev"}
	if got := decodeJSON[link](t, r); got != want {
		t.Errorf("body = %+v, want %+v", got, want)
	}
	if got, ok := s.store.get("go"); !ok || got != want.URL {
		t.Errorf("store.get(%q) = %q, %v; want %q, true", "go", got, ok, want.URL)
	}
}

func TestCreateURL_CodeAtMaxLengthIsAccepted(t *testing.T) {
	s := newTestServer()
	code := strings.Repeat("a", maxCodeLen)

	r := do(s, http.MethodPost, "/urls", `{"code": "`+code+`", "url": "https://go.dev"}`)

	checkJSONResponse(t, r, http.StatusCreated)
}

func TestCreateURL_InvalidRequest(t *testing.T) {
	tooLong := strings.Repeat("a", maxCodeLen+1)
	hugeURL := "https://go.dev/" + strings.Repeat("a", maxBodyBytes)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{"malformed JSON", `{"code": `, http.StatusBadRequest, "invalid JSON body"},
		{"empty body", ``, http.StatusBadRequest, "invalid JSON body"},
		{"wrong field type", `{"code": 1, "url": "https://go.dev"}`, http.StatusBadRequest, "invalid JSON body"},
		{"unknown field", `{"code": "go", "url": "https://go.dev", "extra": 1}`, http.StatusBadRequest, "invalid JSON body"},
		{"two JSON values", `{"code": "go", "url": "https://go.dev"}{}`, http.StatusBadRequest, "body must contain a single JSON value"},
		{"body too large", `{"code": "go", "url": "` + hugeURL + `"}`, http.StatusRequestEntityTooLarge, "request body too large"},
		{"empty code", `{"code": "", "url": "https://go.dev"}`, http.StatusBadRequest, "code must be 1-64 characters"},
		{"code too long", `{"code": "` + tooLong + `", "url": "https://go.dev"}`, http.StatusBadRequest, "code must be 1-64 characters"},
		{"code with slash", `{"code": "a/b", "url": "https://go.dev"}`, http.StatusBadRequest, "code contains invalid characters"},
		{"code with space", `{"code": "a b", "url": "https://go.dev"}`, http.StatusBadRequest, "code contains invalid characters"},
		{"code with non-ASCII", `{"code": "café", "url": "https://go.dev"}`, http.StatusBadRequest, "code contains invalid characters"},
		{"empty url", `{"code": "go", "url": ""}`, http.StatusBadRequest, "url must be an absolute http or https URL"},
		{"relative url", `{"code": "go", "url": "/path"}`, http.StatusBadRequest, "url must be an absolute http or https URL"},
		{"non-http scheme", `{"code": "go", "url": "ftp://go.dev"}`, http.StatusBadRequest, "url must be an absolute http or https URL"},
		{"javascript scheme", `{"code": "go", "url": "javascript:alert(1)"}`, http.StatusBadRequest, "url must be an absolute http or https URL"},
		{"missing host", `{"code": "go", "url": "https://"}`, http.StatusBadRequest, "url must be an absolute http or https URL"},
		{"unparsable url", `{"code": "go", "url": "https://go.dev/%zz"}`, http.StatusBadRequest, "url must be an absolute http or https URL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer()

			r := do(s, http.MethodPost, "/urls", tt.body)

			checkJSONResponse(t, r, tt.wantStatus)
			if got := decodeJSON[errorResponse](t, r); got.Error != tt.wantError {
				t.Errorf("error = %q, want %q", got.Error, tt.wantError)
			}
			if got := len(s.store.all()); got != 0 {
				t.Errorf("store has %d links after a rejected request, want 0", got)
			}
		})
	}
}

func TestCreateURL_DuplicateCodeKeepsOriginal(t *testing.T) {
	s := newTestServer()
	s.store.add("go", "https://go.dev")

	r := do(s, http.MethodPost, "/urls", `{"code": "go", "url": "https://example.com"}`)

	checkJSONResponse(t, r, http.StatusConflict)
	if got, want := decodeJSON[errorResponse](t, r).Error, "code already exists"; got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
	if got, _ := s.store.get("go"); got != "https://go.dev" {
		t.Errorf("store.get(%q) = %q, want original %q", "go", got, "https://go.dev")
	}
}

func TestGetURL_RedirectsToLongURL(t *testing.T) {
	tests := []struct {
		name, longURL string
	}{
		{"bare host", "https://go.dev"},
		{"plain http", "http://example.com"},
		{"path, query and fragment kept as-is", "https://go.dev/doc/effective_go?lang=en#names"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer()
			s.store.add("go", tt.longURL)

			r := do(s, http.MethodGet, "/urls/go", "")

			checkRedirect(t, r, tt.longURL)
		})
	}
}

func TestGetURL_NotFound(t *testing.T) {
	s := newTestServer()

	r := do(s, http.MethodGet, "/urls/missing", "")

	checkJSONResponse(t, r, http.StatusNotFound)
	if got, want := decodeJSON[errorResponse](t, r).Error, "short url not found"; got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
}

func TestCreateThenGet(t *testing.T) {
	s := newTestServer()

	created := do(s, http.MethodPost, "/urls", `{"code": "go", "url": "https://go.dev"}`)
	checkJSONResponse(t, created, http.StatusCreated)

	r := do(s, http.MethodGet, created.Header().Get("Location"), "")

	checkRedirect(t, r, "https://go.dev")
}

func TestListURLs(t *testing.T) {
	t.Run("empty store returns empty object", func(t *testing.T) {
		s := newTestServer()

		r := do(s, http.MethodGet, "/urls", "")

		checkJSONResponse(t, r, http.StatusOK)
		// Clients should get {}, never null.
		if got := strings.TrimSpace(r.Body.String()); got != "{}" {
			t.Errorf("body = %s, want {}", got)
		}
	})

	t.Run("returns all links", func(t *testing.T) {
		s := newTestServer()
		want := links{"go": "https://go.dev", "gh": "https://github.com"}
		for code, url := range want {
			s.store.add(code, url)
		}

		r := do(s, http.MethodGet, "/urls", "")

		checkJSONResponse(t, r, http.StatusOK)
		if got := decodeJSON[links](t, r); !maps.Equal(got, want) {
			t.Errorf("body = %v, want %v", got, want)
		}
	})
}

func TestRoutes_MethodNotAllowed(t *testing.T) {
	tests := []struct {
		method, target string
	}{
		{http.MethodDelete, "/urls"},
		{http.MethodPut, "/urls/go"},
		{http.MethodPost, "/urls/go"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.target, func(t *testing.T) {
			r := do(newTestServer(), tt.method, tt.target, "")

			if r.Code != http.StatusMethodNotAllowed {
				t.Errorf("status = %d, want %d", r.Code, http.StatusMethodNotAllowed)
			}
		})
	}
}

func TestWriteJSON_EncodeErrorReturns500(t *testing.T) {
	s := newTestServer()
	rec := httptest.NewRecorder()

	// Channels can't be marshaled to JSON, so this forces the error path.
	s.writeJSON(rec, http.StatusOK, make(chan int))

	checkJSONResponse(t, rec, http.StatusInternalServerError)
	if got, want := decodeJSON[errorResponse](t, rec).Error, "internal server error"; got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
}
