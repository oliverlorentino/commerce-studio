package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/ai"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
	"github.com/oliverlorentino/commerce-studio/internal/transport"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	if err := os.MkdirAll("data", 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile("data/studio.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("workspace already in use: %w", err)
	}
	db, err := storage.Open("data/studio.db")
	if err != nil {
		return err
	}
	defer db.Close()
	if err := examples(application.Workspace{Store: db}); err != nil {
		return err
	}
	address := os.Getenv("STUDIO_ADDR")
	if address == "" {
		address = "127.0.0.1:3000"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tasks, err := application.NewTasks(ctx, db, 2)
	if err != nil {
		return err
	}
	defer tasks.Close()
	providers, err := ai.NewProviders(os.Getenv("DEEPSEEK_API_KEY"), os.Getenv("OPENAI_API_KEY"), os.Getenv("STUDIO_AI_PROVIDER"))
	if err != nil {
		return err
	}
	handler := transport.New(application.Workspace{Store: db}, providers, tasks, "web/dist")
	server := http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 150 * time.Second, IdleTimeout: 90 * time.Second}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	log.Printf("listening on %s", listener.Addr())
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	select {
	case err := <-stopped:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
			return err
		}
		return nil
	}
}
