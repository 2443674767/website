package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func setting(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func run(ctx context.Context, args []string) error {
	if len(args) > 0 && (len(args) != 1 || args[0] != "migrate-mongo") {
		return errors.New("usage: content [migrate-mongo]")
	}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	store, err := openContent(startup, os.Getenv("CONTENT_DATABASE_URL"))
	cancel()
	if err != nil {
		return err
	}
	defer store.db.Close()
	if len(args) == 1 {
		return store.migrateMongoFromEnv(ctx)
	}
	admin, err := readBlogAdmin(setting("BLOG_ADMIN_USERNAME", "zhangyuan"), os.Getenv("BLOG_ADMIN_PASSWORD_HASH"))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	registerBlog(mux, store, admin)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		check, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := store.db.PingContext(check); err != nil {
			blogUnavailable(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := &http.Server{
		Addr: setting("LISTEN_ADDR", ":8080"), Handler: mux,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
