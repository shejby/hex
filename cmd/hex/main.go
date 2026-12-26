package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/shejby/hex/internal/buildinfo"
	"github.com/shejby/hex/internal/httpserver"
	"github.com/shejby/hex/internal/storage"
)

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Println(buildinfo.String())
		return
	}

	addr := os.Getenv("HEX_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	dataDir := os.Getenv("HEX_DATA_DIR")
	if dataDir == "" {
		dataDir = "./data"
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 15*time.Second)
	store, err := storage.Open(
		startupCtx,
		filepath.Join(dataDir, "hex.db"),
		filepath.Join(dataDir, "imports"),
	)
	cancelStartup()
	if err != nil {
		log.Fatalf("open HEX data store: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close HEX data store: %v", err)
		}
	}()

	server := &http.Server{
		Addr:              addr,
		Handler:           httpserver.New(store),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("HEX listening on %s", addr)
		errCh <- server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server: %v", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
			if closeErr := server.Close(); closeErr != nil {
				log.Printf("force close failed: %v", closeErr)
			}
		}
	}
}
