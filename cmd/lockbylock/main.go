package main

import (
	"log"
	"net/http"
	"time"

	"lockbylock/internal/web"
)

func main() {
	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           web.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("LockByLock запущен по адресу http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
