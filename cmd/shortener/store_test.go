package main

import (
	"fmt"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
)

func TestStoreAdd_ThenGetReturnsURL(t *testing.T) {
	s := newStore()
	code, url := "123", "https://example.com"

	if ok := s.add(code, url); !ok {
		t.Fatalf("add(%q, %q) = false, want true", code, url)
	}

	got, ok := s.get(code)
	if !ok {
		t.Fatalf("get(%q) ok = false, want true", code)
	}
	if got != url {
		t.Errorf("get(%q) = %q, want %q", code, got, url)
	}
}

func TestStoreAdd_MultipleCodesAreAllStored(t *testing.T) {
	s := newStore()
	want := links{
		"123": "https://example.com",
		"456": "https://example2.com",
	}
	for code, url := range want {
		s.add(code, url)
	}

	if got := s.all(); !maps.Equal(got, want) {
		t.Errorf("all() = %v, want %v", got, want)
	}
}

func TestStoreAdd_Concurrent(t *testing.T) {
	const n = 50

	t.Run("distinct codes are all stored", func(t *testing.T) {
		s := newStore()
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				s.add(fmt.Sprintf("code-%d", i), "https://example.com")
			})
		}
		wg.Wait()

		if got := len(s.all()); got != n {
			t.Errorf("len(all()) = %d, want %d", got, n)
		}
	})

	t.Run("same code has a single winner", func(t *testing.T) {
		s := newStore()
		var wg sync.WaitGroup
		var winners atomic.Int32
		for i := range n {
			wg.Go(func() {
				if s.add("same", fmt.Sprintf("https://example.com/%d", i)) {
					winners.Add(1)
				}
			})
		}
		wg.Wait()

		if got := winners.Load(); got != 1 {
			t.Errorf("successful adds = %d, want 1", got)
		}
		if got := len(s.all()); got != 1 {
			t.Errorf("len(all()) = %d, want 1", got)
		}
	})
}
