// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package memorycache

import (
	"sync"
	"testing"
	"time"
)

func held(s *Storage[int, string]) string {
	if v, _, ok := s.Get(1); ok {
		return *v
	}

	return ""
}

func ask(t *testing.T, s *Storage[int, string]) func(string) {
	t.Helper()

	_, keep, ok := s.Get(1)
	if ok {
		t.Fatal("the key is held, want a request")
	}

	return keep
}

func TestAnAnswerExpires(t *testing.T) {
	s, now := New[int, string](), time.Unix(0, 0)
	s.now = func() time.Time { return now }

	ask(t, s)("a")
	now = now.Add(lifetime - time.Nanosecond)
	if got := held(s); got != "a" {
		t.Errorf("before the end of its lifetime: %q, want a", got)
	}

	now = now.Add(time.Nanosecond)
	if got := held(s); got != "" {
		t.Errorf("at the end of its lifetime: %q, want nothing", got)
	}
}

func TestAnAnswerAskedForBeforeADropIsNotKept(t *testing.T) {
	s := New[int, string]()

	keep := ask(t, s)
	s.Delete(1)
	keep("old")

	if got := held(s); got != "" {
		t.Errorf("held %q, want nothing", got)
	}
}

func TestAnEarlierRequestDoesNotReplaceTheAnswerOfALaterOne(t *testing.T) {
	s, now := New[int, string](), time.Unix(0, 0)
	s.now = func() time.Time { return now }

	first := ask(t, s)
	now = now.Add(time.Second)
	ask(t, s)("new")
	first("old")

	if got := held(s); got != "new" {
		t.Errorf("held %q, want new", got)
	}
}

// Run with -race.
func TestTwoRunsAtTheSameTime(t *testing.T) {
	s := New[int, string]()

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for i := range 1000 {
				if _, keep, ok := s.Get(i % 3); !ok {
					keep("a")
				}
				if i%7 == 0 {
					s.Delete(i % 3)
				}
			}
		})
	}
	wg.Wait()
}
