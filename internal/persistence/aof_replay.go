package persistence

import (
	"bufio"
	"errors"
	"io"
	"os"

	"github.com/DavidMWeaver4/go-redis-clone/internal/protocol"
)

type ReplayResult struct {
	Recovered      bool
	TruncatedBytes int64
}

func Replay(path string, apply func(protocol.Value) error) (ReplayResult, error) {
	path, err := validatePath(path)
	if err != nil {
		return ReplayResult{}, err
	}

	file, err := os.OpenFile(path, os.O_RDWR, 0) // #nosec G304 -- path is validated by validatePath
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ReplayResult{}, nil
		}
		return ReplayResult{}, err
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	lastGoodOffset := int64(0)
	result := ReplayResult{}
	for {
		command, err := protocol.Read(reader)
		if err != nil {
			switch {
			case errors.Is(err, io.EOF):
				return result, nil

			case errors.Is(err, protocol.ErrTruncatedRecord):
				info, err := file.Stat()
				if err != nil {
					return result, err
				}

				truncatedBytes := info.Size() - lastGoodOffset
				if lastGoodOffset < 0 || lastGoodOffset > info.Size() ||
					truncatedBytes <= 0 {
					return result, errors.New("invalid AOF truncation offset")
				}
				err = file.Truncate(lastGoodOffset)
				if err != nil {
					return result, err
				}

				err = file.Sync()
				if err != nil {
					return result, err
				}

				result.Recovered = true
				result.TruncatedBytes = truncatedBytes
				return result, nil

			default:
				return result, err
			}
		}

		err = apply(command)
		if err != nil {
			return result, err
		}

		offset, err := file.Seek(0, io.SeekCurrent)
		if err != nil {
			return result, err
		}

		lastGoodOffset = offset - int64(reader.Buffered())
	}
}
