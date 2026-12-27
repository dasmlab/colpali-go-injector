package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"colpali-injector/internal/pgstore"
	"colpali-injector/internal/qdrant"
)

const inboxSettle = 2 * time.Second

type fileStamp struct {
	size int64
	mod  time.Time
}

// watch indexes files dropped in INBOX_DIR. Create and update ingest.
// A finished file moves to done. A failed file moves to failed with the
// error beside it. Removing a finished file deletes that document.
func watch(ctx context.Context) error {
	inbox := env("INBOX_DIR", "/inbox")
	doneDir := filepath.Join(inbox, "done")
	failedDir := filepath.Join(inbox, "failed")
	for _, dir := range []string{inbox, doneDir, failedDir} {
		if err := os.MkdirAll(dir, 0o775); err != nil {
			return err
		}
	}
	fmt.Printf("WATCHING inbox=%s\n", inbox)

	pending := map[string]fileStamp{}
	knownDone := map[string]bool{}
	if names, err := listInboxFiles(doneDir); err != nil {
		return err
	} else {
		for _, name := range names {
			knownDone[name] = true
		}
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if err := watchOnce(ctx, inbox, doneDir, failedDir, pending, knownDone); err != nil {
			fmt.Fprintf(os.Stderr, "watch: %v\n", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func watchOnce(ctx context.Context, inbox, doneDir, failedDir string, pending map[string]fileStamp, knownDone map[string]bool) error {
	names, err := listInboxFiles(inbox)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, name := range names {
		seen[name] = true
		path := filepath.Join(inbox, name)
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		stamp := fileStamp{size: info.Size(), mod: info.ModTime()}
		prev, ok := pending[name]
		pending[name] = stamp
		if !ok || prev.size != stamp.size || !prev.mod.Equal(stamp.mod) {
			continue
		}
		if time.Since(stamp.mod) < inboxSettle {
			continue
		}
		delete(pending, name)
		if err := ingestDropped(ctx, path, doneDir, failedDir); err != nil {
			return err
		}
	}
	for name := range pending {
		if !seen[name] {
			delete(pending, name)
		}
	}

	doneNames, err := listInboxFiles(doneDir)
	if err != nil {
		return err
	}
	present := map[string]bool{}
	for _, name := range doneNames {
		present[name] = true
		knownDone[name] = true
	}
	for name := range knownDone {
		if present[name] {
			continue
		}
		delete(knownDone, name)
		if err := forgetDocument(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

func ingestDropped(ctx context.Context, path, doneDir, failedDir string) error {
	name := filepath.Base(path)
	fmt.Printf("INBOX ingest document=%s\n", name)
	fileCtx, cancel := context.WithTimeout(ctx, 90*time.Minute)
	defer cancel()
	err := ingest(fileCtx, path)
	if err != nil {
		fmt.Printf("INBOX FAILED document=%s err=%v\n", name, err)
		if moveErr := moveInboxFile(path, failedDir, name); moveErr != nil {
			return moveErr
		}
		logPath := filepath.Join(failedDir, name+".log")
		return os.WriteFile(logPath, []byte(err.Error()+"\n"), 0o644)
	}
	return moveInboxFile(path, doneDir, name)
}

func forgetDocument(ctx context.Context, document string) error {
	fmt.Printf("INBOX delete document=%s\n", document)
	vectors := qdrant.NewCollection(env("QDRANT_URL", "http://qdrant:6333"), env("QDRANT_COLLECTION", "pages"))
	if err := vectors.DeleteDocument(ctx, document); err != nil {
		return err
	}
	textStore, err := pgstore.Open(ctx, env("DATABASE_URL", "postgres://colpali:colpali@colpali-pg:5432/colpali?sslmode=disable"))
	if err != nil {
		return err
	}
	defer textStore.Close()
	if err := textStore.DeleteDocument(ctx, document); err != nil {
		return err
	}
	dataDir := env("DATA_DIR", "/data")
	manifestPath := filepath.Join(dataDir, "manifest.json")
	state, err := loadManifest(manifestPath)
	if err != nil {
		return err
	}
	prefix := document + ":"
	for key := range state.Pages {
		if strings.HasPrefix(key, prefix) {
			delete(state.Pages, key)
		}
	}
	delete(state.Texts, document)
	return saveManifest(manifestPath, state)
}

func listInboxFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !inboxName(entry.Name()) {
			continue
		}
		names = append(names, entry.Name())
	}
	return names, nil
}

func inboxName(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf", ".png", ".jpg", ".jpeg", ".mp4", ".m4v", ".mjpeg", ".mjpg", ".avi":
		return true
	default:
		return false
	}
}

func moveInboxFile(src, destDir, name string) error {
	if err := os.MkdirAll(destDir, 0o775); err != nil {
		return err
	}
	dest := filepath.Join(destDir, name)
	if _, err := os.Stat(dest); err == nil {
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		dest = filepath.Join(destDir, fmt.Sprintf("%s-%d%s", stem, time.Now().Unix(), ext))
	}
	return os.Rename(src, dest)
}
