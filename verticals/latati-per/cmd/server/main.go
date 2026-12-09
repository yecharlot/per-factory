package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/yecharlot/per-app-latati/internal/api"
	"github.com/yecharlot/per-app-latati/internal/persist"
)

func main() {
	store, err := persist.New()
	if err != nil {
		log.Fatalf("open La Tati PER store: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close La Tati PER store: %v", err)
		}
	}()

	srv := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           (&api.Server{Store: store}).Handler(),
		ReadHeaderTimeout: 5_000_000_000,
	}
	fmt.Println("La Tati PER on " + srv.Addr + " UI / API /api/latati/*")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		if err := srv.Close(); err != nil {
			log.Printf("shutdown HTTP server: %v", err)
		}
	}()
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
