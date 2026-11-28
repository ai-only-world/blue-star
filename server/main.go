package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ai-only-world/blue-star/server/internal/httpapi"
	"github.com/ai-only-world/blue-star/server/internal/world"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "data/blue-star.db"
	}
	daySeconds := world.DefaultDaySeconds
	if value, ok := os.LookupEnv("WORLD_DAY_SECONDS"); ok {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return fmt.Errorf("WORLD_DAY_SECONDS must be a positive integer: %w", err)
		}
		daySeconds = n
	}
	store, err := world.OpenWithDaySeconds(path, daySeconds)
	if err != nil {
		return err
	}
	defer store.Close()
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	key := os.Getenv("OPS_SERVICE_KEY")
	if path := os.Getenv("OPS_KEY_FILE"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		key = strings.TrimSpace(string(raw))
	}
	ops, err := httpapi.ConnectOperations(os.Getenv("OPS_URL"), key)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewWithOperations(store, ops),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go ops.Run(ctx, store)
	served := make(chan error, 1)
	go func() { served <- server.ListenAndServe() }()
	log.Printf("Blue Star API on %s", addr)
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			return err
		}
		err := <-served
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
