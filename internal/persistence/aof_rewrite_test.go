package persistence

import (
	"testing"

	"github.com/DavidMWeaver4/go-redis-clone/internal/protocol"
	"github.com/DavidMWeaver4/go-redis-clone/internal/store"
)

func TestAOF_RewriteBuffersCommandOnce(t *testing.T) {
	path := "rewrite_buffered_once.aof"
	fullPath, err := validatePath(path)
	if err != nil {
		t.Fatalf("validatePath() error = %v", err)
	}
	cleanupAOFFile(t, fullPath)

	aof, err := NewAOF(AOFConfig{Path: path, FsyncPolicy: FsyncNo})
	if err != nil {
		t.Fatalf("NewAOF() error = %v", err)
	}

	if err := aof.StartRewriteBuffer(); err != nil {
		aof.Close()
		t.Fatalf("StartRewriteBuffer() error = %v", err)
	}

	incr := protocol.NewArray([]protocol.Value{
		protocol.NewBulkString("INCR"),
		protocol.NewBulkString("counter"),
	})
	if err := aof.Append(incr); err != nil {
		aof.Close()
		t.Fatalf("Append() error = %v", err)
	}

	if err := aof.Rewrite(nil); err != nil {
		aof.Close()
		t.Fatalf("Rewrite() error = %v", err)
	}
	if err := aof.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	var replayed []protocol.Value
	if _, err := Replay(path, func(v protocol.Value) error {
		replayed = append(replayed, v)
		return nil
	}); err != nil {
		t.Fatalf("Replay() error = %v", err)
	}

	if len(replayed) != 1 {
		t.Fatalf("replayed %d commands, want 1", len(replayed))
	}
	if replayed[0].Array[0].Str != "INCR" {
		t.Fatalf("command = %q, want INCR", replayed[0].Array[0].Str)
	}
}

func TestAOF_RewriteChunksHashAndZSet(t *testing.T) {
	path := "rewrite_hash_zset.aof"
	fullPath, err := validatePath(path)
	if err != nil {
		t.Fatalf("validatePath() error = %v", err)
	}
	cleanupAOFFile(t, fullPath)

	aof, err := NewAOF(AOFConfig{Path: path, FsyncPolicy: FsyncNo})
	if err != nil {
		t.Fatalf("NewAOF() error = %v", err)
	}

	if err := aof.StartRewriteBuffer(); err != nil {
		aof.Close()
		t.Fatalf("StartRewriteBuffer() error = %v", err)
	}

	snapshot := []store.EntrySnapshot{
		{
			Key:  "hash",
			Type: store.HashType,
			Hash: []store.HashField{
				{Field: "f1", Value: "v1"},
				{Field: "f2", Value: "v2"},
			},
		},
		{
			Key:  "zset",
			Type: store.ZSetType,
			ZSet: []store.ZSetMember{
				{Member: "m1", Score: 1.5},
				{Member: "m2", Score: 2.5},
			},
		},
	}

	if err := aof.Rewrite(snapshot); err != nil {
		aof.Close()
		t.Fatalf("Rewrite() error = %v", err)
	}
	if err := aof.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	var commands []protocol.Value
	if _, err := Replay(path, func(v protocol.Value) error {
		commands = append(commands, v)
		return nil
	}); err != nil {
		t.Fatalf("Replay() error = %v", err)
	}

	for _, command := range commands {
		switch command.Array[0].Str {
		case "HSET", "ZADD":
			if len(command.Array) != 4 {
				t.Errorf("%s has %d elements, want 4 (command + key + 2 args)",
					command.Array[0].Str, len(command.Array))
			}
		}
	}
}
