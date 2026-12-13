package server

import (
	"testing"

	"github.com/DavidMWeaver4/go-redis-clone/internal/persistence"
	"github.com/DavidMWeaver4/go-redis-clone/internal/protocol"
	"github.com/DavidMWeaver4/go-redis-clone/internal/store"
)

func TestCommands_Ping_Success(t *testing.T) {
	s := &Server{}
	c := newTestClient()
	got := ping(s, c, nil)

	if got.Type != protocol.SimpleString {
		t.Fatalf("expected type %v, got %v", protocol.SimpleString, got.Type)
	}

	if got.Str != "PONG" {
		t.Fatalf("expected %q, got %q", "PONG", got.Str)
	}
}

func TestCommands_Set_Success(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	response := set(s, c, []string{"Foo", "Bar"})
	if response.Type != protocol.SimpleString {
		t.Fatalf("expected SimpleString, got %v", response.Type)
	}
	if response.Str != "OK" {
		t.Fatalf("expected OK, got %q", response.Str)
	}
	value, ok, err := s.store.Get("Foo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected key to exist after SET")
	}
	if value != "Bar" {
		t.Fatalf("expected value %q, got %q", "Bar", value)
	}
}
func TestCommands_Set_InvalidArgumentCount(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "no arguments",
			args: []string{},
		},
		{
			name: "one argument",
			args: []string{"Foo"},
		},
		{
			name: "three arguments",
			args: []string{"Foo", "Bar", "Baz"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := set(s, c, tt.args)

			if got.Type != protocol.Error {
				t.Fatalf("expected Error, got %v", got.Type)
			}
		})
	}
}
func TestCommands_Get_Success(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	s.store.Set("Foo", "Bar", 0)

	response := get(s, c, []string{"Foo"})

	if response.Type != protocol.BulkString {
		t.Fatalf("expected BulkString, got %v", response.Type)
	}

	if response.Str != "Bar" {
		t.Fatalf("expected %q, got %q", "Bar", response.Str)
	}
}

func TestCommands_Get_MissingKey(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	response := get(s, c, []string{"Foo"})

	if response.Type != protocol.Null {
		t.Fatalf("expected Null, got %v", response.Type)
	}
}

func TestCommands_Get_InvalidArgumentCount(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	tests := [][]string{
		{},
		{"Foo", "Bar"},
	}

	for _, args := range tests {
		response := get(s, c, args)

		if response.Type != protocol.Error {
			t.Fatalf("expected Error, got %v", response.Type)
		}
	}
}

func TestCommands_Del_Success(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	s.store.Set("Foo", "Bar", 0)

	response := deleteCommand(s, c, []string{"Foo"})

	if response.Type != protocol.Integer {
		t.Fatalf("expected Integer, got %v", response.Type)
	}

	if response.Int != 1 {
		t.Fatalf("expected 1, got %d", response.Int)
	}

	_, ok, err := s.store.Get("Foo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("expected key to be deleted")
	}
}

func TestCommands_Del_MissingKey(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	response := deleteCommand(s, c, []string{"Foo"})

	if response.Type != protocol.Integer {
		t.Fatalf("expected Integer, got %v", response.Type)
	}

	if response.Int != 0 {
		t.Fatalf("expected 0, got %d", response.Int)
	}
}

func TestCommands_Del_InvalidArgumentCount(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	response := deleteCommand(s, c, []string{})

	if response.Type != protocol.Error {
		t.Fatalf("expected Error, got %v", response.Type)
	}
}

func TestCommands_Exists_Success(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	s.store.Set("Foo", "Bar", 0)

	response := exists(s, c, []string{"Foo"})

	if response.Type != protocol.Integer {
		t.Fatalf("expected Integer, got %v", response.Type)
	}

	if response.Int != 1 {
		t.Fatalf("expected 1, got %d", response.Int)
	}
}

func TestCommands_Exists_MissingKey(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	response := exists(s, c, []string{"Foo"})

	if response.Type != protocol.Integer {
		t.Fatalf("expected Integer, got %v", response.Type)
	}

	if response.Int != 0 {
		t.Fatalf("expected 0, got %d", response.Int)
	}
}

func TestCommands_Exists_InvalidArgumentCount(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	response := exists(s, c, []string{})

	if response.Type != protocol.Error {
		t.Fatalf("expected Error, got %v", response.Type)
	}
}
func TestCommands_Del_MultipleKeys(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	s.store.Set("Foo", "Bar", 0)
	s.store.Set("Baz", "Qux", 0)

	response := deleteCommand(s, c, []string{"Foo", "Baz", "Missing"})

	if response.Type != protocol.Integer {
		t.Fatalf("expected Integer, got %v", response.Type)
	}

	if response.Int != 2 {
		t.Fatalf("expected 2, got %d", response.Int)
	}

	_, ok, err := s.store.Get("Foo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("expected Foo to be deleted")
	}

	_, ok, err = s.store.Get("Baz")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("expected Baz to be deleted")
	}
}
func TestCommands_Exists_MultipleKeys(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	s.store.Set("Foo", "Bar", 0)
	s.store.Set("Baz", "Qux", 0)

	response := exists(s, c, []string{"Foo", "Baz", "Missing"})

	if response.Type != protocol.Integer {
		t.Fatalf("expected Integer, got %v", response.Type)
	}

	if response.Int != 2 {
		t.Fatalf("expected 2, got %d", response.Int)
	}
}

func TestCommands_Set_WithExpiration(t *testing.T) {
	s := &Server{
		store: store.New(),
	}
	c := newTestClient()
	response := set(s, c, []string{"Foo", "Bar", "EX", "10"})

	if response.Type != protocol.SimpleString {
		t.Fatalf("expected SimpleString, got %v", response.Type)
	}

	if response.Str != "OK" {
		t.Fatalf("expected OK, got %q", response.Str)
	}

	ttl := s.store.TTL("Foo")

	if ttl <= 0 {
		t.Fatalf("expected positive TTL, got %d", ttl)
	}
}

func TestServer_MarkPersistenceFailed(t *testing.T) {
	s := store.New()
	t.Cleanup(s.Close)
	server := New("", s, nil)

	server.mu.Lock()
	initiallyFailed := server.persistenceFailed
	server.mu.Unlock()

	if initiallyFailed {
		t.Fatal("server should not initially have persistence marked as failed")
	}

	server.markPersistenceFailed(persistence.ErrAOFClosed)

	server.mu.Lock()
	got := server.persistenceFailed
	server.mu.Unlock()

	if !got {
		t.Fatal("expected persistence to be marked as failed")
	}
}

func TestServer_PersistenceUnavailable(t *testing.T) {
	s := store.New()
	t.Cleanup(s.Close)
	server := New("", s, nil)

	server.mu.Lock()
	server.persistenceFailed = true
	server.mu.Unlock()

	if !server.persistenceUnavailable() {
		t.Fatal("expected persistence to be unavailable")
	}
}
