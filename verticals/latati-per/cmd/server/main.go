package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/yecharlot/per-app-latati/internal/api"
	"github.com/yecharlot/per-app-latati/internal/persist"
)

func main() {
	if err := validateConfig(); err != nil {
		log.Fatalf("invalid La Tati deployment configuration: %v", err)
	}

	store, err := persist.New()
	if err != nil {
		log.Fatalf("open La Tati PER store: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close PER store: %v", err)
		}
	}()

	srv := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           (&api.Server{Store: store}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	log.Printf("La Tati PER listening on %s", srv.Addr)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("graceful HTTP shutdown: %v", err)
			_ = srv.Close()
		}
	}()

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("HTTP server stopped: %v", err)
	}
}

func validateConfig() error {
	if envOr("LATATI_ENV", "development") != "production" {
		return nil
	}
	if dir := strings.TrimSpace(os.Getenv("PER_STORE_DIR")); dir == "" || !filepath.IsAbs(dir) {
		return fmt.Errorf("PER_STORE_DIR must be an absolute path on the persistent Render disk")
	}
	if strings.TrimSpace(os.Getenv("LATATI_ADMIN_PIN")) == "" {
		return fmt.Errorf("LATATI_ADMIN_PIN is required in production")
	}
	if len(strings.TrimSpace(os.Getenv("LATATI_ADMIN_TOKEN"))) < 32 {
		return fmt.Errorf("LATATI_ADMIN_TOKEN must contain at least 32 characters")
	}
	origins := strings.Split(os.Getenv("LATATI_ALLOWED_ORIGINS"), ",")
	valid := 0
	for _, raw := range origins {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" || strings.Contains(parsed.Host, "*") {
			return fmt.Errorf("LATATI_ALLOWED_ORIGINS must contain exact HTTPS origins only")
		}
		valid++
	}
	if valid == 0 {
		return fmt.Errorf("LATATI_ALLOWED_ORIGINS must contain at least one exact HTTPS origin")
	}
	return nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
