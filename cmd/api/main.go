package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/thvphuc246/finding-jobs-around/internal/api"
	"github.com/thvphuc246/finding-jobs-around/internal/feeds"
	"github.com/thvphuc246/finding-jobs-around/internal/store"
	"github.com/thvphuc246/finding-jobs-around/internal/useragent"
)

const readHeaderTimeout = 5 * time.Second

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("api failed", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is not set")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	ctx := context.Background()
	db, err := store.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	feedClient := &feeds.Client{
		HTTP:  useragent.PublicClient(30 * time.Second),
		Delay: time.Second,
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           api.Handler(db, feedClient, time.Now),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	log.Info("api listening", "port", port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve api: %w", err)
	}
	return nil
}
