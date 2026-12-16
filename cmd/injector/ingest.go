package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	jsonv2 "encoding/json/v2"

	"colpali-injector/internal/colpali"
	"colpali-injector/internal/granite"
	"colpali-injector/internal/pgstore"
	"colpali-injector/internal/qdrant"
	"colpali-injector/internal/render"
)

type manifest struct {
	Pages map[string]string `json:"pages"`
}

func ingest(ctx context.Context, pdfPath string) error {
	pdf, err := os.ReadFile(pdfPath)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(pdf)
	fileSHA := hex.EncodeToString(sum[:])
	document := filepath.Base(pdfPath)

	dataDir := env("DATA_DIR", "/data")
	outDir := filepath.Join(dataDir, "pages", document)
	var pages []render.Page
	switch strings.ToLower(filepath.Ext(pdfPath)) {
	case ".mjpeg", ".mjpg", ".avi":
		pages, err = render.Frames(pdfPath, outDir)
	default:
		pages, err = render.Pages(ctx, pdfPath, outDir)
	}
	if err != nil {
		return err
	}
	state, err := loadManifest(filepath.Join(dataDir, "manifest.json"))
	if err != nil {
		return err
	}

	colpaliClient := colpali.New(env("COLPALI_URL", "http://colpali-gateway:8000"))
	graniteClient := granite.New(env("GRANITE_URL", "http://granite:8080"))
	vectors := qdrant.New(env("QDRANT_URL", "http://qdrant:6333"))
	textStore, err := pgstore.Open(ctx, env("DATABASE_URL", "postgres://colpali:colpali@colpali-pg:5432/colpali?sslmode=disable"))
	if err != nil {
		return err
	}
	defer textStore.Close()

	embedded := 0
	skipped := 0
	for _, page := range pages {
		image, err := os.ReadFile(page.ImagePath)
		if err != nil {
			return err
		}
		imageSum := sha256.Sum256(image)
		imageSHA := hex.EncodeToString(imageSum[:])
		key := fmt.Sprintf("%s:%d", document, page.Number)
		if state.Pages[key] == imageSHA {
			skipped++
			fmt.Printf("page %d skipped sha=%s\n", page.Number, imageSHA[:12])
		} else {
			embedding, err := colpaliClient.EmbedImage(ctx, image)
			if err != nil {
				return fmt.Errorf("page %d: %w", page.Number, err)
			}
			if err := vectors.Upsert(ctx, pointID(key), embedding.Embeddings, document, page.Number, imageSHA, embedding.Model); err != nil {
				return fmt.Errorf("page %d qdrant: %w", page.Number, err)
			}
			state.Pages[key] = imageSHA
			embedded++
			fmt.Printf("page %d embedded vectors=%d sha=%s\n", page.Number, embedding.Vectors, imageSHA[:12])
		}
		if err := textStore.UpsertPage(ctx, document, fileSHA, pdfPath, page.Number, page.Text); err != nil {
			return err
		}
		if strings.TrimSpace(page.Text) != "" {
			dense, err := graniteClient.Embed(ctx, page.Text)
			if err != nil {
				return fmt.Errorf("page %d granite: %w", page.Number, err)
			}
			if err := textStore.SetEmbedding(ctx, document, page.Number, dense); err != nil {
				return err
			}
		}
	}
	if err := saveManifest(filepath.Join(dataDir, "manifest.json"), state); err != nil {
		return err
	}
	fmt.Printf("INGEST COMPLETE document=%s pages=%d embedded=%d skipped=%d\n", document, len(pages), embedded, skipped)
	return nil
}

func loadManifest(path string) (manifest, error) {
	state := manifest{Pages: map[string]string{}}
	body, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	if err := jsonv2.Unmarshal(body, &state); err != nil {
		return state, err
	}
	if state.Pages == nil {
		state.Pages = map[string]string{}
	}
	return state, nil
}

func saveManifest(path string, state manifest) error {
	body, err := jsonv2.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o644)
}

func pointID(key string) string {
	sum := sha256.Sum256([]byte(key))
	sum[6] = (sum[6] & 0x0f) | 0x40
	sum[8] = (sum[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}
