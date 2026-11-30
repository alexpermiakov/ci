package main

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
)

const maxBodyBytes = 65 << 10
const maxCodeLen = 64

type link struct {
	Code string `json:"code"`
	URL  string `json:"url"`
}

type server struct {
	store  *store
	logger *slog.Logger
}

type errorResponse struct {
	Error string `json:"error"`
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /urls", s.listUrls)
	mux.HandleFunc("GET /urls/{code}", s.getURL)
	mux.HandleFunc("POST /urls", s.createURL)

	return mux
}

func (s *server) listUrls(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, s.store.all())
}

func (s *server) createURL(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	req := link{}

	if err := dec.Decode(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			s.writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}

		s.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		s.writeError(w, http.StatusBadRequest, "body must contain a single JSON value")
		return
	}

	if msg := validateLink(req); msg != "" {
		s.writeError(w, http.StatusBadRequest, msg)
		return
	}

	if !s.store.add(req.Code, req.URL) {
		s.writeError(w, http.StatusConflict, "code already exists")
		return
	}

	w.Header().Set("Location", "/urls/"+url.PathEscape(req.Code))
	s.writeJSON(w, http.StatusCreated, req)
}

func (s *server) getURL(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	longURL, ok := s.store.get(code)
	if !ok {
		s.writeError(w, http.StatusNotFound, "short url not found")
		return
	}
	http.Redirect(w, r, longURL, http.StatusFound)
}

func validateLink(req link) string {
	if len(req.Code) < 1 || len(req.Code) > maxCodeLen {
		return "code must be 1-64 characters"
	}

	for _, c := range req.Code {
		valid := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_' || c >= '0' && c <= '9'
		if !valid {
			return "code contains invalid characters"
		}
	}

	parsedUrl, err := url.Parse(req.URL)
	if err != nil || parsedUrl.Scheme != "http" && parsedUrl.Scheme != "https" || parsedUrl.Host == "" {
		return "url must be an absolute http or https URL"
	}

	return ""
}

func (s *server) writeJSON(w http.ResponseWriter, status int, v any) {
	bytes, err := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")

	if err != nil {
		s.logger.Error("encode response", "err", err)
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"internal server error"}` + "\n"))
		return
	}

	w.WriteHeader(status)
	if _, err := w.Write(bytes); err != nil {
		s.logger.Warn("write response", "err", err)
	}
}

func (s *server) writeError(w http.ResponseWriter, status int, msg string) {
	s.writeJSON(w, status, errorResponse{msg})
}
