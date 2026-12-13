package store

import (
	"context"
	"time"
)

func (s *Store) TTL(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.data[key]
	if !ok {
		return -2
	}
	if entry.ExpiresAt.IsZero() {
		return -1
	}
	if isExpired(entry) {
		delete(s.data, key)
		return -2
	}
	return int(time.Until(entry.ExpiresAt) / time.Second)
}

func isExpired(entry Entry) bool {
	return !entry.ExpiresAt.IsZero() && !time.Now().Before(entry.ExpiresAt)
}

func (s *Store) Expire(key string, ttl time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.getEntry(key)
	if !ok {
		return false
	}
	if ttl <= 0 {
		delete(s.data, key)
		return true
	}

	entry.ExpiresAt = time.Now().Add(ttl)
	s.data[key] = entry
	return true
}

func (s *Store) Persist(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.getEntry(key)
	if !ok {
		return false
	}
	if entry.ExpiresAt.IsZero() {
		return false
	}
	entry.ExpiresAt = time.Time{}
	s.data[key] = entry
	return true
}

func (s *Store) expirationLoop(ctx context.Context) {
	defer s.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.deleteExpired()
		}
	}
}
func (s *Store) deleteExpired() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for key, entry := range s.data {
		if isExpired(entry) {
			delete(s.data, key)
		}
	}
}

func (s *Store) deleteIfExpired(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.data[key]
	if ok && isExpired(entry) {
		delete(s.data, key)
	}
}
