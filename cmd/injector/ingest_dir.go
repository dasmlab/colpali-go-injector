package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"colpali-injector/internal/colpali"
	"colpali-injector/internal/docling"
	"colpali-injector/internal/granite"
	"colpali-injector/internal/pgstore"
	"colpali-injector/internal/qdrant"
	"colpali-injector/internal/render"
)

// prepared is one PDF whose pages have been rendered and hashed.
type prepared struct {
	document string
	path     string
	fileSHA  string
	pdf      []byte
	pages    []render.Page
	imageSHA map[int]string
}

type textResult struct {
	chunks []pgstore.StoredChunk
	err    error
}

type openPaper struct {
	prepared
	started time.Time
	result  <-chan textResult
}

// ingestDir keeps two papers open. Docling chunks paper N on the CPU while
// ColPali embeds paper N+1 on the GPU. Granite waits for that Docling call
// and does not run beside ColPali.
func ingestDir(ctx context.Context, dir string) error {
	paths, err := pdfPaths(dir)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("no pdfs in %s", dir)
	}

	dataDir := env("DATA_DIR", "/data")
	manifestPath := filepath.Join(dataDir, "manifest.json")
	state, err := loadManifest(manifestPath)
	if err != nil {
		return err
	}

	colpaliClient := colpali.New(env("COLPALI_URL", "http://colpali-gateway:8000"))
	graniteClient := granite.New(env("GRANITE_URL", "http://granite:8080"))
	doclingClient := docling.New(env("DOCLING_URL", "http://docling:8080"))
	vectors := qdrant.NewCollection(env("QDRANT_URL", "http://qdrant:6333"), env("QDRANT_COLLECTION", "pages"))
	textStore, err := pgstore.Open(ctx, env("DATABASE_URL", "postgres://colpali:colpali@colpali-pg:5432/colpali?sslmode=disable"))
	if err != nil {
		return err
	}
	defer textStore.Close()

	var pending *openPaper
	var failures []string
	sweepStarted := time.Now()
	finish := func(paper *openPaper) error {
		result := <-paper.result
		if result.err != nil {
			fmt.Printf("TEXT FAILED document=%s err=%v\n", paper.document, result.err)
			failures = append(failures, paper.document)
			return nil
		}
		stored, err := textStore.ReplaceChunks(ctx, paper.document, paper.fileSHA, paper.path, fitGraniteChunks(paper.document, result.chunks))
		if err != nil {
			return err
		}
		for _, chunk := range stored {
			dense, err := graniteClient.Embed(ctx, chunk.Text)
			if err != nil {
				return fmt.Errorf("chunk %s granite: %w", chunk.ID, err)
			}
			if err := textStore.SetEmbedding(ctx, chunk.ID, dense); err != nil {
				return err
			}
		}
		state.Texts[paper.document] = paper.fileSHA
		if err := saveManifest(manifestPath, state); err != nil {
			return err
		}
		elapsed := time.Since(paper.started).Seconds()
		fmt.Printf("INGEST COMPLETE document=%s chunks=%d text_seconds=%.1f\n", paper.document, len(stored), elapsed)
		return nil
	}

	for _, path := range paths {
		paper, err := preparePDF(ctx, dataDir, path)
		if err != nil {
			return err
		}
		if paperDone(state, paper) {
			fmt.Printf("document %s skipped\n", paper.document)
			continue
		}
		if pending != nil {
			fmt.Printf("overlap colpali=%s docling=%s\n", paper.document, pending.document)
		}
		visualStarted := time.Now()
		embedded, skipped, err := embedNewPages(ctx, colpaliClient, vectors, manifestPath, state, paper)
		if err != nil {
			if pending != nil {
				_ = finish(pending)
			}
			return err
		}
		fmt.Printf("pages stored document=%s embedded=%d skipped=%d visual_seconds=%.1f\n", paper.document, embedded, skipped, time.Since(visualStarted).Seconds())
		if pending != nil {
			if err := finish(pending); err != nil {
				return err
			}
		}
		pending = &openPaper{
			prepared: paper,
			started:  time.Now(),
			result:   startDocling(ctx, doclingClient, paper),
		}
	}
	if pending != nil {
		if err := finish(pending); err != nil {
			return err
		}
	}
	if len(failures) > 0 {
		retryPath := filepath.Join(dataDir, "ingest-dir.retry")
		body := strings.Join(failures, "\n") + "\n"
		if err := os.WriteFile(retryPath, []byte(body), 0o644); err != nil {
			return err
		}
		return fmt.Errorf("%d papers failed the text pass, listed in %s", len(failures), retryPath)
	}
	fmt.Printf("INGEST DIR COMPLETE pdfs=%d seconds=%.1f\n", len(paths), time.Since(sweepStarted).Seconds())
	return nil
}

func pdfPaths(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.ToLower(filepath.Ext(entry.Name())) != ".pdf" {
			continue
		}
		paths = append(paths, filepath.Join(dir, entry.Name()))
	}
	sort.Strings(paths)
	return paths, nil
}

func preparePDF(ctx context.Context, dataDir, path string) (prepared, error) {
	pdf, err := os.ReadFile(path)
	if err != nil {
		return prepared{}, err
	}
	sum := sha256.Sum256(pdf)
	document := filepath.Base(path)
	pages, err := render.Pages(ctx, path, filepath.Join(dataDir, "pages", document))
	if err != nil {
		return prepared{}, fmt.Errorf("%s: %w", document, err)
	}
	hashes := make(map[int]string, len(pages))
	for _, page := range pages {
		image, err := os.ReadFile(page.ImagePath)
		if err != nil {
			return prepared{}, err
		}
		imageSum := sha256.Sum256(image)
		hashes[page.Number] = hex.EncodeToString(imageSum[:])
	}
	return prepared{
		document: document,
		path:     path,
		fileSHA:  hex.EncodeToString(sum[:]),
		pdf:      pdf,
		pages:    pages,
		imageSHA: hashes,
	}, nil
}

func paperDone(state manifest, paper prepared) bool {
	if state.Texts[paper.document] != paper.fileSHA || len(paper.pages) == 0 {
		return false
	}
	for _, page := range paper.pages {
		key := fmt.Sprintf("%s:%d", paper.document, page.Number)
		if state.Pages[key] != paper.imageSHA[page.Number] {
			return false
		}
	}
	return true
}

func embedNewPages(ctx context.Context, client *colpali.Client, vectors *qdrant.Client, manifestPath string, state manifest, paper prepared) (int, int, error) {
	embedded := 0
	skipped := 0
	for _, page := range paper.pages {
		imageSHA := paper.imageSHA[page.Number]
		key := fmt.Sprintf("%s:%d", paper.document, page.Number)
		if state.Pages[key] == imageSHA {
			skipped++
			fmt.Printf("page %d skipped sha=%s\n", page.Number, imageSHA[:12])
			continue
		}
		image, err := os.ReadFile(page.ImagePath)
		if err != nil {
			return embedded, skipped, err
		}
		embedding, err := client.EmbedImage(ctx, image)
		if err != nil {
			return embedded, skipped, fmt.Errorf("page %d: %w", page.Number, err)
		}
		var stamp *int
		if page.HasTime {
			value := page.TimestampMS
			stamp = &value
		}
		if err := vectors.Upsert(ctx, pointID(key), embedding.Embeddings, paper.document, page.Number, imageSHA, embedding.Model, stamp); err != nil {
			return embedded, skipped, fmt.Errorf("page %d qdrant: %w", page.Number, err)
		}
		state.Pages[key] = imageSHA
		if err := saveManifest(manifestPath, state); err != nil {
			return embedded, skipped, err
		}
		embedded++
		fmt.Printf("page %d embedded vectors=%d sha=%s\n", page.Number, embedding.Vectors, imageSHA[:12])
	}
	return embedded, skipped, nil
}

func startDocling(ctx context.Context, client *docling.Client, paper prepared) <-chan textResult {
	ch := make(chan textResult, 1)
	go func() {
		chunks, err := textChunks(ctx, client, nil, ".pdf", paper.document, paper.pdf, paper.pages, "")
		ch <- textResult{chunks: chunks, err: err}
	}()
	return ch
}
