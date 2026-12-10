package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/yecharlot/per-app-latati/internal/persist"
)

func main() {
	backupPath := flag.String("backup", "", "path to a verified La Tati PER backup archive")
	targetPath := flag.String("target", defaultStorePath(), "PER store directory to replace after staged validation")
	flag.Parse()
	if *backupPath == "" {
		log.Fatal("-backup is required")
	}
	file, err := os.Open(*backupPath)
	if err != nil {
		log.Fatalf("open backup archive: %v", err)
	}
	defer file.Close()

	manifest, previousPath, err := persist.RestoreBackupToPath(context.Background(), *targetPath, file)
	if err != nil {
		log.Fatalf("restore La Tati PER store: %v", err)
	}
	fmt.Printf("Restored PER store: entries=%d sha256=%s\n", manifest.EntryCount, manifest.SHA256)
	if previousPath != "" {
		fmt.Printf("Previous store retained at: %s\n", previousPath)
	}
}

func defaultStorePath() string {
	if configured := os.Getenv("PER_STORE_DIR"); configured != "" {
		return configured
	}
	if legacyDir := os.Getenv("PER_DATA_DIR"); legacyDir != "" {
		return filepath.Join(legacyDir, "per")
	}
	return filepath.Join("data", "per")
}
