package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DavidMWeaver4/go-redis-clone/internal/persistence"
	"github.com/DavidMWeaver4/go-redis-clone/internal/protocol"
	"github.com/DavidMWeaver4/go-redis-clone/internal/store"
)

func TestServer_RewriteAOF_RoundTripsAllTypes(t *testing.T) {
	dirName := filepath.Join("test-aof", filepath.Base(t.TempDir()))
	fileName := filepath.Join(dirName, "rewrite.aof")

	if err := os.MkdirAll(filepath.Join("data", dirName), 0o755); err != nil {
		t.Fatalf("create AOF test directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(filepath.Join("data", dirName)); err != nil {
			t.Errorf("remove AOF test directory: %v", err)
		}
	})

	original := store.New()
	defer original.Close()

	original.Set("string", "value", 0)
	if _, err := original.RPush("list", "a", "b"); err != nil {
		t.Fatalf("RPush() error = %v", err)
	}
	if _, err := original.HSet("hash", "f1", "v1"); err != nil {
		t.Fatalf("HSet(f1) error = %v", err)
	}
	if _, err := original.HSet("hash", "f2", "v2"); err != nil {
		t.Fatalf("HSet(f2) error = %v", err)
	}
	if _, err := original.ZAdd("zset", 1.5, "m1"); err != nil {
		t.Fatalf("ZAdd(m1) error = %v", err)
	}
	if _, err := original.ZAdd("zset", 2.5, "m2"); err != nil {
		t.Fatalf("ZAdd(m2) error = %v", err)
	}

	aof, err := persistence.NewAOF(persistence.AOFConfig{
		Path:        fileName,
		FsyncPolicy: persistence.FsyncNo,
	})
	if err != nil {
		t.Fatalf("NewAOF() error = %v", err)
	}

	srv := New("", original, aof)
	if err := srv.RewriteAOF(); err != nil {
		aof.Close()
		t.Fatalf("RewriteAOF() error = %v", err)
	}
	if err := aof.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	restored := store.New()
	defer restored.Close()
	restoreSrv := New("", restored, nil)

	if _, err := persistence.Replay(fileName, restoreSrv.ReplayCommand); err != nil {
		t.Fatalf("Replay() error = %v", err)
	}

	value, ok, err := restored.Get("string")
	if err != nil || !ok || value != "value" {
		t.Fatalf("restored string = %q, %v, %v; want value, true, nil", value, ok, err)
	}

	list, err := restored.LRange("list", 0, -1)
	if err != nil {
		t.Fatalf("LRange() error = %v", err)
	}
	if len(list) != 2 || list[0] != "a" || list[1] != "b" {
		t.Fatalf("restored list = %v, want [a b]", list)
	}

	hashValue, ok, err := restored.HGet("hash", "f2")
	if err != nil || !ok || hashValue != "v2" {
		t.Fatalf("restored hash.f2 = %q, %v, %v; want v2, true, nil", hashValue, ok, err)
	}

	score, ok, err := restored.ZScore("zset", "m2")
	if err != nil || !ok || score != 2.5 {
		t.Fatalf("restored zset.m2 = %v, %v, %v; want 2.5, true, nil", score, ok, err)
	}
}

func TestServer_RewriteAOF_ConcurrentWritesStayConsistent(t *testing.T) {
	dirName := filepath.Join("test-aof", filepath.Base(t.TempDir()))
	fileName := filepath.Join(dirName, "rewrite_concurrent.aof")

	if err := os.MkdirAll(filepath.Join("data", dirName), 0o755); err != nil {
		t.Fatalf("create AOF test directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(filepath.Join("data", dirName)); err != nil {
			t.Errorf("remove AOF test directory: %v", err)
		}
	})

	original := store.New()
	defer original.Close()
	original.Set("counter", "0", 0)

	aof, err := persistence.NewAOF(persistence.AOFConfig{
		Path:        fileName,
		FsyncPolicy: persistence.FsyncNo,
	})
	if err != nil {
		t.Fatalf("NewAOF() error = %v", err)
	}

	srv := New("", original, aof)

	const writes = 500
	firstWrite := make(chan struct{})
	done := make(chan struct{})

	go func() {
		defer close(done)
		for i := 0; i < writes; i++ {
			command := protocol.NewArray([]protocol.Value{
				protocol.NewBulkString("INCR"),
				protocol.NewBulkString("counter"),
			})
			response := srv.execute(&Client{}, command)
			if i == 0 {
				close(firstWrite)
			}
			if response.Type == protocol.Error {
				t.Errorf("INCR failed: %s", response.Str)
				return
			}
		}
	}()

	<-firstWrite
	if err := srv.RewriteAOF(); err != nil {
		aof.Close()
		t.Fatalf("RewriteAOF() error = %v", err)
	}
	<-done

	inMemory, ok, err := original.Get("counter")
	if err != nil {
		t.Fatalf("Get(counter) error = %v", err)
	}
	if !ok {
		t.Fatal("expected counter to exist")
	}

	if err := aof.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	restored := store.New()
	defer restored.Close()
	restoreSrv := New("", restored, nil)

	if _, err := persistence.Replay(fileName, restoreSrv.ReplayCommand); err != nil {
		t.Fatalf("Replay() error = %v", err)
	}

	restoredValue, ok, err := restored.Get("counter")
	if err != nil {
		t.Fatalf("restored Get(counter) error = %v", err)
	}
	if !ok {
		t.Fatal("expected restored counter to exist")
	}
	if restoredValue != inMemory {
		t.Fatalf("restored counter = %q, want %q", restoredValue, inMemory)
	}
}
func TestServer_BgRewriteAOF(t *testing.T) {
	dirName := filepath.Join("test-aof", filepath.Base(t.TempDir()))
	fileName := filepath.Join(dirName, "rewrite_bg.aof")

	if err := os.MkdirAll(filepath.Join("data", dirName), 0o755); err != nil {
		t.Fatalf("create AOF test directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(filepath.Join("data", dirName)); err != nil {
			t.Errorf("remove AOF test directory: %v", err)
		}
	})

	original := store.New()
	defer original.Close()
	original.Set("foo", "bar", 0)

	aof, err := persistence.NewAOF(persistence.AOFConfig{
		Path:        fileName,
		FsyncPolicy: persistence.FsyncNo,
	})
	if err != nil {
		t.Fatalf("NewAOF() error = %v", err)
	}

	srv := New("", original, aof)

	command := protocol.NewArray([]protocol.Value{
		protocol.NewBulkString("BGREWRITEAOF"),
	})
	response := srv.execute(&Client{}, command)
	if response.Type == protocol.Error {
		t.Fatalf("BGREWRITEAOF error = %s", response.Str)
	}

	srv.wg.Wait()

	if err := aof.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	restored := store.New()
	defer restored.Close()
	restoreSrv := New("", restored, nil)

	if _, err := persistence.Replay(fileName, restoreSrv.ReplayCommand); err != nil {
		t.Fatalf("Replay() error = %v", err)
	}

	value, ok, err := restored.Get("foo")
	if err != nil || !ok || value != "bar" {
		t.Fatalf("restored foo = %q, %v, %v; want bar, true, nil", value, ok, err)
	}
}
