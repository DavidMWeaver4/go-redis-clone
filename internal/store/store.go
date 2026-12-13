package store

import (
	"context"
	"sync"
	"time"

	"github.com/DavidMWeaver4/go-redis-clone/internal/store/skiplist"
)

type Store struct {
	mu     sync.RWMutex
	data   map[string]Entry
	cancel context.CancelFunc
	wg     sync.WaitGroup
}
type ValueType int

const (
	InvalidType ValueType = iota
	StringType
	ListType
	HashType
	ZSetType
)

type Entry struct {
	Type      ValueType
	String    string
	List      List
	Hash      Hash
	ZSet      ZSet
	ExpiresAt time.Time
}
type List struct {
	values []string
}
type Hash struct {
	values map[string]string
}
type ZSet struct {
	scores map[string]float64
	list   *skiplist.SkipList
}
type KeyValue struct {
	Key   string
	Value string
}
type EntrySnapshot struct {
	Key       string
	Type      ValueType
	String    string
	List      []string
	Hash      []HashField
	ZSet      []ZSetMember
	ExpiresAt time.Time
}
type ZSetMember struct {
	Member string
	Score  float64
}
type HashField struct {
	Field string
	Value string
}

func New() *Store {
	return NewStore()
}
func NewStore() *Store {
	ctx, cancel := context.WithCancel(context.Background())

	s := &Store{
		data:   make(map[string]Entry),
		cancel: cancel,
	}

	s.wg.Add(1)
	go s.expirationLoop(ctx)

	return s
}
func (s *Store) Close() {
	s.cancel()
	s.wg.Wait()
}

func (s *Store) getEntry(key string) (Entry, bool) {
	entry, ok := s.data[key]
	if !ok {
		return Entry{}, false
	}
	if isExpired(entry) {
		delete(s.data, key)
		return Entry{}, false
	}
	return entry, true
}

func (s *Store) getEntryForWrite(key string) (Entry, bool) {
	entry, ok := s.data[key]
	if !ok || isExpired(entry) {
		return Entry{}, false
	}
	return entry, true
}

func (s *Store) Snapshot() []EntrySnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	snapshot := make([]EntrySnapshot, 0, len(s.data))
	now := time.Now()

	for key, entry := range s.data {
		if !entry.ExpiresAt.IsZero() && !entry.ExpiresAt.After(now) {
			continue
		}

		item := EntrySnapshot{
			Key:       key,
			Type:      entry.Type,
			String:    entry.String,
			ExpiresAt: entry.ExpiresAt,
		}

		switch entry.Type {
		case ListType:
			item.List = append([]string(nil), entry.List.values...)

		case HashType:
			item.Hash = make([]HashField, 0, len(entry.Hash.values))

			for field, value := range entry.Hash.values {
				item.Hash = append(item.Hash, HashField{
					Field: field,
					Value: value,
				})
			}

		case ZSetType:
			item.ZSet = make([]ZSetMember, 0, len(entry.ZSet.scores))

			for member, score := range entry.ZSet.scores {
				item.ZSet = append(item.ZSet, ZSetMember{
					Member: member,
					Score:  score,
				})
			}
		}

		snapshot = append(snapshot, item)
	}

	return snapshot
}
