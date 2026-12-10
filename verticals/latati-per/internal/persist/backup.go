package persist

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	per "github.com/yecharlot/PrismaTec-PER/runtime"
)

// RestoreBackupToPath restores into a sibling staging directory, validates the
// La Tati organism and shop aggregate, then replaces the directory using two same-filesystem renames with rollback on install failure.
// The previous target is retained as a timestamped sibling for rollback.
// The running La Tati process must be stopped before calling this function.
func RestoreBackupToPath(ctx context.Context, target string, src io.Reader) (per.BackupManifest, string, error) {
	if src == nil || target == "" {
		return per.BackupManifest{}, "", fmt.Errorf("latati: backup reader and target path are required")
	}
	absolute, err := filepath.Abs(target)
	if err != nil {
		return per.BackupManifest{}, "", fmt.Errorf("latati: resolve restore target: %w", err)
	}
	absolute = filepath.Clean(absolute)
	base := filepath.Base(absolute)
	parent := filepath.Dir(absolute)
	if base == "." || base == string(filepath.Separator) || parent == absolute {
		return per.BackupManifest{}, "", fmt.Errorf("latati: unsafe restore target")
	}
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return per.BackupManifest{}, "", fmt.Errorf("latati: create restore parent: %w", err)
	}

	stage, err := os.MkdirTemp(parent, "."+base+".restore-*")
	if err != nil {
		return per.BackupManifest{}, "", fmt.Errorf("latati: create restore staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()

	runtime, err := per.OpenIPFSStore(stage)
	if err != nil {
		return per.BackupManifest{}, "", fmt.Errorf("latati: open isolated restore store: %w", err)
	}
	manifest, err := runtime.RestoreBackup(ctx, src)
	if err != nil {
		_ = runtime.Close()
		return per.BackupManifest{}, "", fmt.Errorf("latati: restore PER archive: %w", err)
	}

	identity := per.Identity{
		RootCID: per.RootCID("root:latati:shop:default"),
		NodeID:  per.NodeID(envOr("PER_NODE_ID", "latati-node")),
		PeerID:  per.PeerID(os.Getenv("PER_PEER_ID")),
	}
	entity, err := per.RecoverEntity(ctx, per.Config{
		Identity:      identity,
		Authority:     per.NewAuthority(serviceActor, nil),
		Initial:       map[string]string{stateKey: "{}"},
		Authenticator: serviceAuthenticator{},
		Persister:     runtime,
		Outbox:        runtime,
	})
	if err != nil {
		_ = runtime.Close()
		return per.BackupManifest{}, "", fmt.Errorf("latati: recovered backup has no valid shop organism: %w", err)
	}
	candidate := &Store{}
	if err := candidate.restore(entity.Snapshot()); err != nil {
		_ = runtime.Close()
		return per.BackupManifest{}, "", fmt.Errorf("latati: restored shop aggregate is invalid: %w", err)
	}
	if err := runtime.Close(); err != nil {
		return per.BackupManifest{}, "", fmt.Errorf("latati: close staged PER store: %w", err)
	}

	backupPath := ""
	if info, statErr := os.Lstat(absolute); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return per.BackupManifest{}, "", fmt.Errorf("latati: restore target must be a real directory")
		}
		backupPath = absolute + ".pre-restore-" + time.Now().UTC().Format("20060102T150405.000000000Z")
		if _, err := os.Lstat(backupPath); err == nil {
			return per.BackupManifest{}, "", fmt.Errorf("latati: rollback path already exists")
		} else if !os.IsNotExist(err) {
			return per.BackupManifest{}, "", fmt.Errorf("latati: inspect rollback path: %w", err)
		}
		if err := os.Rename(absolute, backupPath); err != nil {
			return per.BackupManifest{}, "", fmt.Errorf("latati: preserve previous PER store: %w", err)
		}
	} else if !os.IsNotExist(statErr) {
		return per.BackupManifest{}, "", fmt.Errorf("latati: inspect restore target: %w", statErr)
	}

	if err := os.Rename(stage, absolute); err != nil {
		if backupPath != "" {
			if rollbackErr := os.Rename(backupPath, absolute); rollbackErr != nil {
				return per.BackupManifest{}, backupPath, fmt.Errorf("latati: install restored store failed: %v; rollback failed: %w", err, rollbackErr)
			}
		}
		return per.BackupManifest{}, "", fmt.Errorf("latati: install restored PER store: %w", err)
	}
	return manifest, backupPath, nil
}
