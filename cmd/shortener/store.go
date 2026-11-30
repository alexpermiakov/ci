package main

import (
	"maps"
	"sync"
)

type links map[string]string

type store struct {
	links links
	mu    sync.RWMutex
}

func newStore() *store {
	return &store{links: links{}}
}

func (s *store) add(code, url string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.links[code]; ok {
		return false
	}

	s.links[code] = url

	return true
}

func (s *store) get(code string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.links[code]
	return v, ok
}

func (s *store) all() links {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return maps.Clone(s.links)
}
