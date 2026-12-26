package persistence

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/DavidMWeaver4/go-redis-clone/internal/protocol"
	"github.com/DavidMWeaver4/go-redis-clone/internal/store"
)

var (
	ErrRewriteActive   = errors.New("AOF rewrite already active")
	ErrRewriteInactive = errors.New("AOF rewrite is not active")
)

func (a *AOF) Rewrite(snapshot []store.EntrySnapshot) error {
	a.mu.Lock()
	if a.file == nil {
		a.mu.Unlock()
		return ErrAOFClosed
	}
	if !a.rewriteActive {
		a.mu.Unlock()
		return ErrRewriteInactive
	}
	if a.rewriteRunning {
		a.mu.Unlock()
		return ErrRewriteActive
	}
	a.rewriteRunning = true
	a.mu.Unlock()

	file, tempPath, err := a.createRewriteFile()
	if err != nil {
		a.abortRewrite(nil, "")
		return err
	}
	err = a.writeSnapshotFile(file, snapshot)
	if err != nil {
		a.abortRewrite(file, tempPath)
		return fmt.Errorf("write AOF snapshot error: %w", err)
	}
	err = a.finalizeRewrite(file, tempPath)
	if err != nil {
		a.abortRewrite(file, tempPath)
		return fmt.Errorf("finalize AOF rewrite error: %w", err)
	}

	return nil
}

func (a *AOF) createRewriteFile() (*os.File, string, error) {
	a.mu.Lock()
	path := a.path
	a.mu.Unlock()

	if path == "" {
		return nil, "", ErrInvalidPath
	}
	dir := filepath.Dir(path)
	pattern := filepath.Base(path) + ".rewrite-*"

	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, "", err
	}
	err = file.Chmod(0o600)
	if err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return nil, "", err
	}
	return file, file.Name(), nil
}
func (a *AOF) writeSnapshotFile(file *os.File, snapshot []store.EntrySnapshot) error {
	entries := append([]store.EntrySnapshot(nil), snapshot...)
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Key < entries[j].Key
	})
	for _, entry := range entries {
		if !entry.ExpiresAt.IsZero() && !entry.ExpiresAt.After(time.Now()) {
			continue
		}
		switch entry.Type {
		case store.StringType:
			err := writeSnapshotCommand(file, "SET", entry.Key, entry.String)
			if err != nil {
				return err
			}
		case store.ListType:
			if len(entry.List) == 0 {
				continue
			}

			args := []string{"RPUSH", entry.Key}
			args = append(args, entry.List...)

			err := writeSnapshotCommand(file, args...)
			if err != nil {
				return err
			}

		case store.HashType:
			if len(entry.Hash) == 0 {
				continue
			}

			fields := append([]store.HashField(nil), entry.Hash...)
			sort.Slice(fields, func(i, j int) bool {
				return fields[i].Field < fields[j].Field
			})

			for _, field := range fields {
				err := writeSnapshotCommand(file, "HSET", entry.Key, field.Field, field.Value)
				if err != nil {
					return err
				}
			}

		case store.ZSetType:
			if len(entry.ZSet) == 0 {
				continue
			}

			members := append([]store.ZSetMember(nil), entry.ZSet...)
			sort.Slice(members, func(i, j int) bool {
				return members[i].Member < members[j].Member
			})

			for _, member := range members {
				score := strconv.FormatFloat(member.Score, 'g', -1, 64)
				err := writeSnapshotCommand(file, "ZADD", entry.Key, score, member.Member)
				if err != nil {
					return err
				}
			}

		default:
			return fmt.Errorf("unsupported snapshot entry type %d for key %q", entry.Type, entry.Key)
		}

		if !entry.ExpiresAt.IsZero() {
			err := writeSnapshotExpiration(file, entry)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func (a *AOF) finalizeRewrite(file *os.File, tempPath string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.file == nil {
		return ErrAOFClosed
	}
	if !a.rewriteActive {
		return ErrRewriteInactive
	}

	for _, command := range a.rewriteBuffer {
		err := protocol.Write(file, command)
		if err != nil {
			return fmt.Errorf("write buffered command error: %w", err)
		}
	}

	err := file.Sync()
	if err != nil {
		return fmt.Errorf("sync rewritten AOF error: %w", err)
	}
	err = file.Close()
	if err != nil {
		return fmt.Errorf("close error: %w", err)
	}
	if err := os.Rename(tempPath, a.path); err != nil {
		return fmt.Errorf("replace AOF file: %w", err)
	}

	oldFile := a.file

	newFile, err := os.OpenFile(a.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		a.file = nil
		a.rewriteActive = false
		a.rewriteRunning = false
		a.rewriteBuffer = nil
		closeErr := oldFile.Close()
		return errors.Join(fmt.Errorf("open rewritten AOF: %w", err), closeErr)
	}

	a.file = newFile
	a.rewriteActive = false
	a.rewriteRunning = false
	a.rewriteBuffer = nil

	dirErr := syncDir(filepath.Dir(a.path))
	closeErr := oldFile.Close()

	return errors.Join(dirErr, closeErr)
}

func syncDir(dirPath string) error {
	dir, err := os.Open(dirPath) // #nosec G304 -- dirPath is derived from the validated AOF path
	if err != nil {
		return fmt.Errorf("open AOF directory: %w", err)
	}

	if err := dir.Sync(); err != nil {
		_ = dir.Close()
		return fmt.Errorf("sync AOF directory: %w", err)
	}

	if err := dir.Close(); err != nil {
		return fmt.Errorf("close AOF directory: %w", err)
	}

	return nil
}

func (a *AOF) abortRewrite(file *os.File, tempPath string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if file != nil && file != a.file {
		_ = file.Close()
	}
	if tempPath != "" {
		_ = os.Remove(tempPath)
	}

	a.rewriteActive = false
	a.rewriteRunning = false
	a.rewriteBuffer = nil
}
func writeSnapshotCommand(w io.Writer, args ...string) error {
	values := make([]protocol.Value, len(args))
	for i, arg := range args {
		values[i] = protocol.NewBulkString(arg)
	}
	command := protocol.NewArray(values)
	return protocol.Write(w, command)
}
func writeSnapshotExpiration(w io.Writer, entry store.EntrySnapshot) error {
	remaining := time.Until(entry.ExpiresAt)

	if remaining <= 0 {
		return writeSnapshotCommand(w, "DEL", entry.Key)
	}

	seconds := int64(math.Ceil(remaining.Seconds()))

	return writeSnapshotCommand(w, "EXPIRE", entry.Key, strconv.FormatInt(seconds, 10))
}
