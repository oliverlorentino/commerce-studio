package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/ai"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
	"github.com/oliverlorentino/commerce-studio/internal/transport"
)

func main() {
	if err := os.MkdirAll("data", 0700); err != nil {
		log.Fatal(err)
	}
	db, err := storage.Open("data/studio.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := examples(application.Workspace{Store: db}); err != nil {
		log.Fatal(err)
	}
	address := os.Getenv("STUDIO_ADDR")
	if address == "" {
		address = "127.0.0.1:3000"
	}
	handler := transport.New(application.Workspace{Store: db}, ai.Client{Key: os.Getenv("OPENAI_API_KEY")}, "web/dist")
	server := http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 150 * time.Second, IdleTimeout: 90 * time.Second}
	log.Fatal(server.ListenAndServe())
}
