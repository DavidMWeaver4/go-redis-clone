package server

import (
	"errors"
	"log"

	"github.com/DavidMWeaver4/go-redis-clone/internal/protocol"
	"github.com/DavidMWeaver4/go-redis-clone/internal/store"
)

func (s *Server) RewriteAOF() error {
	snapshot, err := s.beginRewrite()
	if err != nil {
		return err
	}
	return s.aof.Rewrite(snapshot)
}
func (s *Server) beginRewrite() ([]store.EntrySnapshot, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	if s.aof == nil {
		return nil, errors.New("AOF is not enabled")
	}
	err := s.aof.StartRewriteBuffer()
	if err != nil {
		return nil, err
	}
	return s.store.Snapshot(), nil
}

// TODO add admin check one authentication layer is added
func bgrewriteaof(s *Server, client *Client, args []string) protocol.Value {
	if len(args) != 0 {
		return protocol.NewError("wrong number of arguments for 'BGREWRITEAOF'")
	}
	snapshot, err := s.beginRewrite()
	if err != nil {
		return protocol.NewError(err.Error())
	}
	aof := s.aof
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		err := aof.Rewrite(snapshot)
		if err != nil {
			log.Printf("AOF rewrite failed: %v", err)
		}
	}()
	return protocol.NewSimpleString("Background append only file rewriting started")
}
