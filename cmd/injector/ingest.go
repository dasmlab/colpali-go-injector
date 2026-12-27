package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	jsonv2 "encoding/json/v2"

	"colpali-injector/internal/colpali"
	"colpali-injector/internal/docling"
	"colpali-injector/internal/granite"
	"colpali-injector/internal/pgstore"
	"colpali-injector/internal/qdrant"
	"colpali-injector/internal/render"
	"colpali-injector/internal/whisper"
)

type manifest struct {
	Pages map[string]string `json:"pages"`
	Texts map[string]string `json:"texts,omitempty"`
}

func ingest(ctx context.Context, pdfPath string) error {
	started := time.Now()
	pdf, err := os.ReadFile(pdfPath)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(pdf)
	fileSHA := hex.EncodeToString(sum[:])
	document := filepath.Base(pdfPath)

	dataDir := env("DATA_DIR", "/data")
	outDir := filepath.Join(dataDir, "pages", document)
	ext := strings.ToLower(filepath.Ext(pdfPath))
	var pages []render.Page
	audioPath := ""
	switch ext {
	case ".mjpeg", ".mjpg":
		pages, err = render.Frames(pdfPath, outDir)
	case ".avi":
		pages, err = render.Frames(pdfPath, outDir)
		if err != nil {
			return fmt.Errorf("%s is not motion JPEG; use .mp4", document)
		}
	case ".mp4", ".m4v":
		pages, audioPath, err = render.Sample(ctx, pdfPath, outDir)
	case ".png", ".jpg", ".jpeg":
		pages, err = render.Still(pdfPath, outDir)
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
	doclingClient := docling.New(env("DOCLING_URL", "http://docling:8080"))
	whisperClient := whisper.New(env("WHISPER_URL", "http://whisper:8080"))
	vectors := qdrant.NewCollection(env("QDRANT_URL", "http://qdrant:6333"), env("QDRANT_COLLECTION", "pages"))
	textStore, err := pgstore.Open(ctx, env("DATABASE_URL", "postgres://colpali:colpali@colpali-pg:5432/colpali?sslmode=disable"))
	if err != nil {
		return err
	}
	defer textStore.Close()

	manifestPath := filepath.Join(dataDir, "manifest.json")
	media := ext != ".pdf"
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
			var stamp *int
			if page.HasTime {
				value := page.TimestampMS
				stamp = &value
			}
			if err := vectors.Upsert(ctx, pointID(key), embedding.Embeddings, document, page.Number, imageSHA, embedding.Model, stamp); err != nil {
				return fmt.Errorf("page %d qdrant: %w", page.Number, err)
			}
			state.Pages[key] = imageSHA
			if err := saveManifest(manifestPath, state); err != nil {
				return err
			}
			embedded++
			fmt.Printf("page %d embedded vectors=%d sha=%s\n", page.Number, embedding.Vectors, imageSHA[:12])
		}
		if page.HasTime {
			fmt.Printf("LIVE UPSERT document=%s page=%d timestamp_ms=%d\n", document, page.Number, page.TimestampMS)
		} else {
			fmt.Printf("LIVE UPSERT document=%s page=%d\n", document, page.Number)
		}
		if media {
			if err := storeFrameText(ctx, doclingClient, graniteClient, textStore, document, fileSHA, pdfPath, page); err != nil {
				return err
			}
		}
	}
	texts, err := textChunks(ctx, doclingClient, whisperClient, ext, document, pdf, pages, audioPath)
	if err != nil {
		return err
	}
	stored, err := textStore.ReplaceChunks(ctx, document, fileSHA, pdfPath, fitGraniteChunks(document, texts))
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
	state.Texts[document] = fileSHA
	if err := saveManifest(manifestPath, state); err != nil {
		return err
	}
	elapsed := time.Since(started).Seconds()
	rate := 0.0
	if embedded > 0 && elapsed > 0 {
		rate = float64(embedded) / elapsed
	}
	fmt.Printf("INGEST COMPLETE document=%s pages=%d embedded=%d skipped=%d chunks=%d seconds=%.1f pages_per_second=%.2f\n", document, len(pages), embedded, skipped, len(stored), elapsed, rate)
	return nil
}

func textChunks(ctx context.Context, client *docling.Client, speech *whisper.Client, ext, document string, body []byte, pages []render.Page, audioPath string) ([]pgstore.StoredChunk, error) {
	if ext == ".pdf" {
		chunks, err := client.Chunk(ctx, document, body)
		if err != nil {
			return nil, err
		}
		if len(chunks) == 0 {
			return nil, fmt.Errorf("docling returned no chunks for %s", document)
		}
		stored := make([]pgstore.StoredChunk, 0, len(chunks))
		for _, chunk := range chunks {
			if chunk.Label == "section_header" || chunk.Label == "title" {
				fmt.Printf("page %d docling label=%s\n", chunk.Page, chunk.Label)
			}
			stored = append(stored, pgstore.StoredChunk{Page: chunk.Page, Text: chunk.Text})
		}
		return stored, nil
	}
	return mediaChunks(ctx, client, speech, pages, audioPath)
}

func storeFrameText(ctx context.Context, client *docling.Client, graniteClient *granite.Client, textStore *pgstore.Store, document, fileSHA, source string, page render.Page) error {
	text, err := frameOCR(ctx, client, page)
	if err != nil {
		return err
	}
	if text == "" {
		return nil
	}
	chunk, err := textStore.PutPageChunk(ctx, document, fileSHA, source, page.Number, text)
	if err != nil {
		return err
	}
	dense, err := graniteClient.Embed(ctx, chunk.Text)
	if err != nil {
		return fmt.Errorf("chunk %s granite: %w", chunk.ID, err)
	}
	if err := textStore.SetEmbedding(ctx, chunk.ID, dense); err != nil {
		return err
	}
	fmt.Printf("LIVE TEXT document=%s page=%d\n", document, page.Number)
	return nil
}

func frameOCR(ctx context.Context, client *docling.Client, page render.Page) (string, error) {
	image, err := os.ReadFile(page.ImagePath)
	if err != nil {
		return "", err
	}
	chunks, err := client.Chunk(ctx, filepath.Base(page.ImagePath), image)
	if err != nil {
		return "", fmt.Errorf("page %d docling: %w", page.Number, err)
	}
	var text strings.Builder
	for _, chunk := range chunks {
		text.WriteString(chunk.Text)
		text.WriteByte('\n')
	}
	return strings.TrimSpace(text.String()), nil
}

func mediaChunks(ctx context.Context, client *docling.Client, speech *whisper.Client, pages []render.Page, audioPath string) ([]pgstore.StoredChunk, error) {
	var segments []whisper.Segment
	if audioPath == "" {
		fmt.Println("audio=none")
	} else {
		var err error
		segments, err = speech.Transcribe(ctx, audioPath)
		if err != nil {
			return nil, err
		}
	}
	stored := make([]pgstore.StoredChunk, 0, len(pages))
	for _, page := range pages {
		ocr, err := frameOCR(ctx, client, page)
		if err != nil {
			return nil, err
		}
		var text strings.Builder
		if ocr != "" {
			text.WriteString(ocr)
			text.WriteByte('\n')
		}
		for _, segment := range segments {
			mid := (segment.StartMS + segment.EndMS) / 2
			window := page.IntervalMS
			if window <= 0 {
				window = 1000
			}
			if page.HasTime && mid >= page.TimestampMS && mid < page.TimestampMS+window {
				text.WriteString(segment.Text)
				text.WriteByte('\n')
			}
		}
		combined := strings.TrimSpace(text.String())
		if combined == "" {
			fmt.Printf("page %d text=empty\n", page.Number)
			continue
		}
		stored = append(stored, pgstore.StoredChunk{Page: page.Number, Text: combined})
	}
	return stored, nil
}

func loadManifest(path string) (manifest, error) {
	state := manifest{Pages: map[string]string{}, Texts: map[string]string{}}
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
	if state.Texts == nil {
		state.Texts = map[string]string{}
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
