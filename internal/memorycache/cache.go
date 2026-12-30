// Copyright (c) BunnyWay d.o.o.
// SPDX-License-Identifier: MPL-2.0

package memorycache

import (
	"sync"
	"time"
)

// lifetime is how long an answer is served: long enough for the reads of one run to share it, short enough that a
// process which lives long sees a change made elsewhere at its next run.
const lifetime = 5 * time.Second

type Storage[K comparable, V any] struct {
	mu    sync.Mutex
	items map[K]entry[V]
	// drops counts the drops of each key, so that an answer asked for before a drop is not kept after it.
	drops map[K]uint64
	now   func() time.Time
}

type entry[V any] struct {
	value V
	// asked is when the request for the value began: the value is at least that old.
	asked time.Time
}

func New[K comparable, V any]() *Storage[K, V] {
	return &Storage[K, V]{
		items: make(map[K]entry[V], 32),
		drops: make(map[K]uint64),
		now:   time.Now,
	}
}

// Get returns the value of the key while it is fresh. Otherwise the caller asks for the value and hands it to
// keep, which holds it unless the key was dropped since this call, or holds the answer of a later request.
func (s *Storage[K, V]) Get(key K) (value *V, keep func(V), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	asked := s.now()
	if e, found := s.items[key]; found && asked.Sub(e.asked) < lifetime {
		return &e.value, nil, true
	}

	drops := s.drops[key]

	return nil, func(v V) {
		s.mu.Lock()
		defer s.mu.Unlock()

		if s.drops[key] != drops || s.items[key].asked.After(asked) {
			return
		}

		s.items[key] = entry[V]{value: v, asked: asked}
	}, false
}

func (s *Storage[K, V]) Delete(key K) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.drops[key]++
	delete(s.items, key)
}
