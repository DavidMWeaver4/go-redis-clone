package persistence

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/DavidMWeaver4/go-redis-clone/internal/protocol"
)

func TestAOF_ReplayReadsCommands(t *testing.T) {
	fileName := createTempAOFFile(t)

	aof, err := NewAOF(AOFConfig{
		Path:        fileName,
		FsyncPolicy: FsyncAlways,
	})
	if err != nil {
		t.Fatalf("create AOF: %v", err)
	}

	setName := protocol.NewArray([]protocol.Value{
		protocol.NewBulkString("SET"),
		protocol.NewBulkString("name"),
		protocol.NewBulkString("David"),
	})
	err = aof.Append(setName)
	if err != nil {
		aof.Close()
		t.Fatalf("append SET name command: %v", err)
	}

	setLanguage := protocol.NewArray([]protocol.Value{
		protocol.NewBulkString("SET"),
		protocol.NewBulkString("language"),
		protocol.NewBulkString("Go"),
	})
	err = aof.Append(setLanguage)
	if err != nil {
		aof.Close()
		t.Fatalf("append SET language command: %v", err)
	}

	err = aof.Close()
	if err != nil {
		t.Fatalf("close AOF: %v", err)
	}

	var replayed []protocol.Value

	result, err := Replay(fileName, func(command protocol.Value) error {
		replayed = append(replayed, command)
		return nil
	})
	if err != nil {
		t.Fatalf("Replay() error: %v", err)
	}
	if result.Recovered {
		t.Errorf("truncated %d from final record", result.TruncatedBytes)
	}
	if len(replayed) != 2 {
		t.Fatalf("expected 2 replayed commands, got %d", len(replayed))
	}
	if !reflect.DeepEqual(replayed[0], setName) {
		t.Errorf("first replayed command = %#v, want %#v", replayed[0], setName)
	}
	if !reflect.DeepEqual(replayed[1], setLanguage) {
		t.Errorf("second replayed command = %#v, want %#v", replayed[1], setLanguage)
	}
}

func TestAOF_ReplayEmptyFile(t *testing.T) {
	fileName := createTempAOFFile(t)

	replayed := false

	result, err := Replay(fileName, func(command protocol.Value) error {
		replayed = true
		return nil
	})
	if err != nil {
		t.Fatalf("Replay() error: %v", err)
	}
	if result.Recovered {
		t.Errorf("truncated %d from final record", result.TruncatedBytes)
	}
	if replayed {
		t.Fatal("Replay() invoked callback for an empty AOF")
	}
}

func TestAOF_ReopenAndAppend(t *testing.T) {
	fileName := createTempAOFFile(t)

	aof, err := NewAOF(AOFConfig{
		Path:        fileName,
		FsyncPolicy: FsyncAlways,
	})
	if err != nil {
		t.Fatalf("create AOF: %v", err)
	}

	setName := protocol.NewArray([]protocol.Value{
		protocol.NewBulkString("SET"),
		protocol.NewBulkString("name"),
		protocol.NewBulkString("David"),
	})
	err = aof.Append(setName)
	if err != nil {
		t.Fatalf("append SET name command: %v", err)
	}

	setLanguage := protocol.NewArray([]protocol.Value{
		protocol.NewBulkString("SET"),
		protocol.NewBulkString("language"),
		protocol.NewBulkString("Go"),
	})
	err = aof.Append(setLanguage)
	if err != nil {
		t.Fatalf("append SET language command: %v", err)
	}

	err = aof.Close()
	if err != nil {
		t.Fatalf("close AOF: %v", err)
	}
	aof, err = NewAOF(AOFConfig{
		Path:        fileName,
		FsyncPolicy: FsyncAlways,
	})
	if err != nil {
		t.Fatalf("reopen AOF: %v", err)
	}

	setName2 := protocol.NewArray([]protocol.Value{
		protocol.NewBulkString("SET"),
		protocol.NewBulkString("name2"),
		protocol.NewBulkString("Linh"),
	})
	err = aof.Append(setName2)
	if err != nil {
		aof.Close()
		t.Fatalf("append SET name2 command: %v", err)
	}

	err = aof.Close()
	if err != nil {
		t.Fatalf("close reopened AOF: %v", err)
	}

	var replayed []protocol.Value
	result, err := Replay(fileName, func(command protocol.Value) error {
		replayed = append(replayed, command)
		return nil
	})
	if err != nil {
		t.Fatalf("Replay() error: %v", err)
	}
	if result.Recovered {
		t.Errorf("%d bytes were truncated", result.TruncatedBytes)
	}

	if len(replayed) != 3 {
		t.Fatalf("expected 3 replayed commands, got %d", len(replayed))
	}
	if !reflect.DeepEqual(replayed[0], setName) {
		t.Errorf("first replayed command = %#v, want %#v", replayed[0], setName)
	}
	if !reflect.DeepEqual(replayed[1], setLanguage) {
		t.Errorf("second replayed command = %#v, want %#v", replayed[1], setLanguage)
	}
	if !reflect.DeepEqual(replayed[2], setName2) {
		t.Errorf("third replayed command = %#v, want %#v", replayed[2], setName2)
	}
}
func TestAOF_ReplayTruncatedFinalRecord(t *testing.T) {
	fileName := createTempAOFFile(t)

	aof, err := NewAOF(AOFConfig{
		Path:        fileName,
		FsyncPolicy: FsyncAlways,
	})
	if err != nil {
		t.Fatalf("create AOF: %v", err)
	}

	setName := protocol.NewArray([]protocol.Value{
		protocol.NewBulkString("SET"),
		protocol.NewBulkString("name"),
		protocol.NewBulkString("David"),
	})

	if err := aof.Append(setName); err != nil {
		aof.Close()
		t.Fatalf("append SET name command: %v", err)
	}

	if err := aof.Close(); err != nil {
		t.Fatalf("close AOF: %v", err)
	}

	filePath := filepath.Join("data", fileName)

	file, err := os.OpenFile(filePath, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatalf("open AOF file: %v", err)
	}

	truncatedRecord := "*2\r\n$3\r\nSET\r\n$4\r\n"
	if _, err := file.WriteString(truncatedRecord); err != nil {
		file.Close()
		t.Fatalf("append truncated record: %v", err)
	}

	if err := file.Close(); err != nil {
		t.Fatalf("close AOF file: %v", err)
	}

	originalInfo, err := os.Stat(filePath)
	if err != nil {
		t.Fatalf("stat original AOF: %v", err)
	}
	originalSize := originalInfo.Size()

	var replayed []protocol.Value

	result, err := Replay(fileName, func(command protocol.Value) error {
		replayed = append(replayed, command)
		return nil
	})
	if err != nil {
		t.Fatalf("Replay() unexpected error: %v", err)
	}

	if !result.Recovered {
		t.Fatal("expected AOF recovery")
	}

	if result.TruncatedBytes != int64(len(truncatedRecord)) {
		t.Errorf("truncated bytes = %d, want %d",
			result.TruncatedBytes, len(truncatedRecord))
	}

	if len(replayed) != 1 {
		t.Fatalf("expected 1 complete command to be replayed, got %d", len(replayed))
	}

	if !reflect.DeepEqual(replayed[0], setName) {
		t.Errorf("first replayed command = %#v, want %#v", replayed[0], setName)
	}

	recoveredInfo, err := os.Stat(filePath)
	if err != nil {
		t.Fatalf("stat recovered AOF: %v", err)
	}

	if recoveredInfo.Size() != originalSize-int64(len(truncatedRecord)) {
		t.Errorf("recovered file size = %d, want %d",
			recoveredInfo.Size(),
			originalSize-int64(len(truncatedRecord)))
	}
	secondResult, err := Replay(fileName, func(command protocol.Value) error {
		return nil
	})
	if err != nil {
		t.Fatalf("second Replay() unexpected error: %v", err)
	}

	if secondResult.Recovered {
		t.Error("expected second replay not to recover AOF again")
	}

	if secondResult.TruncatedBytes != 0 {
		t.Errorf("second replay truncated bytes = %d, want 0",
			secondResult.TruncatedBytes)
	}
}

func TestAOF_ReplayOnlyTruncatedRecord(t *testing.T) {
	fileName := createTempAOFFile(t)
	filePath := filepath.Join("data", fileName)

	truncatedRecord := "*2\r\n$3\r\nSET\r\n$4\r\n"

	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatalf("open AOF file: %v", err)
	}

	if _, err := file.WriteString(truncatedRecord); err != nil {
		file.Close()
		t.Fatalf("write truncated record: %v", err)
	}

	if err := file.Close(); err != nil {
		t.Fatalf("close AOF file: %v", err)
	}

	var replayed []protocol.Value

	result, err := Replay(fileName, func(command protocol.Value) error {
		replayed = append(replayed, command)
		return nil
	})
	if err != nil {
		t.Fatalf("Replay() unexpected error: %v", err)
	}

	if !result.Recovered {
		t.Fatal("expected AOF recovery")
	}

	if result.TruncatedBytes != int64(len(truncatedRecord)) {
		t.Errorf("truncated bytes = %d, want %d",
			result.TruncatedBytes, len(truncatedRecord))
	}

	if len(replayed) != 0 {
		t.Errorf("expected 0 commands replayed, got %d", len(replayed))
	}

	info, err := os.Stat(filePath)
	if err != nil {
		t.Fatalf("stat recovered AOF: %v", err)
	}

	if info.Size() != 0 {
		t.Errorf("recovered AOF size = %d, want 0", info.Size())
	}
}

/*
 *
 *
 * Helper
 *
 *
 */

func createTempAOFFile(t *testing.T) string {
	t.Helper()

	dirName := filepath.Join("test-aof", filepath.Base(t.TempDir()))
	fileName := filepath.Join(dirName, "test.aof")
	fullDir := filepath.Join("data", dirName)

	err := os.MkdirAll(fullDir, 0o755)
	if err != nil {
		t.Fatalf("create AOF test directory: %v", err)
	}

	t.Cleanup(func() {
		err := os.RemoveAll(fullDir)
		if err != nil {
			t.Errorf("remove AOF test directory: %v", err)
		}
	})

	return fileName
}
