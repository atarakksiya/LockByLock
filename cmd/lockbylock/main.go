package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"lockbylock/internal/game"
	"lockbylock/internal/store/sqlite"
	"lockbylock/internal/web"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := os.Getenv("LOCKBYLOCK_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	dbPath := os.Getenv("LOCKBYLOCK_DB")
	if dbPath == "" {
		dbPath = filepath.Join("data", "lockbylock.sqlite")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return err
	}
	store, err := sqlite.Open(context.Background(), dbPath)
	if err != nil {
		return err
	}
	defer store.Close()

	server := &http.Server{
		Addr:              addr,
		Handler:           web.NewHandler(game.New(store)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	log.Printf("LockByLock запущен по адресу http://%s", listener.Addr())
	return server.Serve(listener)
}
