package server

import (
	"errors"

	"github.com/DavidMWeaver4/go-redis-clone/internal/protocol"
)

func ping(s *Server, client *Client, args []string) protocol.Value {
	return protocol.NewSimpleString("PONG")
}

func deleteCommand(s *Server, client *Client, args []string) protocol.Value {
	deleted, err := s.executeDeleteCommand(args)
	if err != nil {
		return protocol.NewError(err.Error())
	}
	return protocol.NewInteger(int64(deleted))
}
func (s *Server) executeDeleteCommand(args []string) (int, error) {
	if len(args) < 1 {
		return 0, errors.New("need at least 1 argument for 'DEL'")
	}
	deleted := 0
	for _, key := range args {
		deleted += s.store.Delete(key)
	}
	return deleted, nil
}
func (s *Server) replayDeleteCommand(args []string) error {
	_, err := s.executeDeleteCommand(args)
	return err
}
func exists(s *Server, client *Client, args []string) protocol.Value {
	if len(args) < 1 {
		return protocol.NewError("need at least 1 argument for 'EXISTS'")
	}
	count := 0
	for _, key := range args {
		if s.store.Exists(key) {
			count++
		}
	}
	return protocol.NewInteger(int64(count))
}
