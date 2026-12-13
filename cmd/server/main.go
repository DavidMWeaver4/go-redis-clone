package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/DavidMWeaver4/go-redis-clone/internal/persistence"
	"github.com/DavidMWeaver4/go-redis-clone/internal/server"
	"github.com/DavidMWeaver4/go-redis-clone/internal/store"
)

func main() {
	s := store.New()
	defer s.Close()
	aof, err := persistence.NewAOF(persistence.AOFConfig{
		Path:        aofFilePath,
		FsyncPolicy: fsyncPolicy,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer aof.Close()

	srv := server.New(serverAddr, s, aof)
	result, err := persistence.Replay(aofFilePath, srv.ReplayCommand)
	if err != nil {
		log.Fatal(err)
	}
	if result.Recovered {
		log.Printf("AOF recovered: truncated %d bytes from incomplete final record", result.TruncatedBytes)
	}

	go func() {
		err := srv.ListenAndServe()
		if err != nil {
			log.Printf("server error: %v", err)
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	log.Printf("server shutdown signal acknowledged")
	shutdown, cancel := context.WithTimeout(context.Background(), shutdownTime)
	defer cancel()
	err = srv.Shutdown(shutdown)
	if err != nil {
		log.Printf("server shutdown timed out or failed: %v", err)
		return
	}
	log.Println("server has been successfully shutdown")
}
