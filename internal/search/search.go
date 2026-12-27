package search

import (
	"context"
	"fmt"
	"os"

	"colpali-injector/benchmarks/score"
	"colpali-injector/internal/colpali"
	"colpali-injector/internal/granite"
	"colpali-injector/internal/pgstore"
	"colpali-injector/internal/qdrant"
	"colpali-injector/internal/retrieve"
)

// Row is one search hit. TimestampMS is set when the hit is a video frame.
type Row struct {
	Document    string  `json:"document"`
	Page        int     `json:"page"`
	TimestampMS *int    `json:"timestamp_ms,omitempty"`
	Snippet     string  `json:"snippet"`
	Score       float64 `json:"score"`
	Mode        string  `json:"mode"`
}

// Lists are the four injector rankings for one question.
type Lists struct {
	Visual []Row `json:"visual"`
	Text   []Row `json:"text"`
	Dense  []Row `json:"dense"`
	Fused  []Row `json:"fused"`
}

type Engine struct {
	colpali *colpali.Client
	granite *granite.Client
	vectors *qdrant.Client
	text    *pgstore.Store
}

func Open(ctx context.Context) (*Engine, error) {
	text, err := pgstore.Open(ctx, env("DATABASE_URL", "postgres://colpali:colpali@colpali-pg:5432/colpali?sslmode=disable"))
	if err != nil {
		return nil, err
	}
	return &Engine{
		colpali: colpali.New(env("COLPALI_URL", "http://colpali-gateway:8000")),
		granite: granite.New(env("GRANITE_URL", "http://granite:8080")),
		vectors: qdrant.NewCollection(env("QDRANT_URL", "http://qdrant:6333"), env("QDRANT_COLLECTION", "pages")),
		text:    text,
	}, nil
}

func (e *Engine) Close() {
	e.text.Close()
}

func (e *Engine) Search(ctx context.Context, question string, limit int) (Lists, error) {
	if question == "" {
		return Lists{}, fmt.Errorf("question is empty")
	}
	if limit < 1 {
		limit = 5
	}
	embedding, err := e.colpali.EmbedQuery(ctx, question)
	if err != nil {
		return Lists{}, err
	}
	visualRaw, err := e.vectors.Query(ctx, embedding.Embeddings, limit)
	if err != nil {
		return Lists{}, err
	}
	textRaw, err := e.text.Search(ctx, question, limit)
	if err != nil {
		return Lists{}, err
	}
	denseVector, err := e.granite.Embed(ctx, question)
	if err != nil {
		return Lists{}, err
	}
	denseRaw, err := e.text.SearchDense(ctx, denseVector, limit)
	if err != nil {
		return Lists{}, err
	}
	visualHits := visualScoreHits(visualRaw)
	textHits := textScoreHits(textRaw, "text")
	denseHits := textScoreHits(denseRaw, "dense")
	fusedHits := retrieve.RRF(60, visualHits, textHits, denseHits)
	if len(fusedHits) > limit {
		fusedHits = fusedHits[:limit]
	}
	visual, err := e.rows(ctx, visualRaw, visualHits, "visual")
	if err != nil {
		return Lists{}, err
	}
	text, err := e.rowsFromScore(ctx, textHits)
	if err != nil {
		return Lists{}, err
	}
	dense, err := e.rowsFromScore(ctx, denseHits)
	if err != nil {
		return Lists{}, err
	}
	fused, err := e.rowsFromScore(ctx, fusedHits)
	if err != nil {
		return Lists{}, err
	}
	stampVisual(fused, visualRaw)
	return Lists{Visual: visual, Text: text, Dense: dense, Fused: fused}, nil
}

func (e *Engine) rows(ctx context.Context, raw []qdrant.Hit, hits []score.Hit, mode string) ([]Row, error) {
	out := make([]Row, 0, len(hits))
	for i, hit := range hits {
		row := Row{Document: hit.Document, Page: hit.Page, Score: hit.Score, Mode: mode}
		if i < len(raw) {
			row.TimestampMS = raw[i].TimestampMS
		}
		snippet, err := e.text.PageSnippet(ctx, hit.Document, hit.Page)
		if err != nil {
			return nil, err
		}
		row.Snippet = snippet
		out = append(out, row)
	}
	return out, nil
}

func (e *Engine) rowsFromScore(ctx context.Context, hits []score.Hit) ([]Row, error) {
	out := make([]Row, 0, len(hits))
	for _, hit := range hits {
		snippet, err := e.text.PageSnippet(ctx, hit.Document, hit.Page)
		if err != nil {
			return nil, err
		}
		out = append(out, Row{
			Document: hit.Document,
			Page:     hit.Page,
			Snippet:  snippet,
			Score:    hit.Score,
			Mode:     hit.Mode,
		})
	}
	return out, nil
}

func stampVisual(rows []Row, visual []qdrant.Hit) {
	stamps := map[string]*int{}
	for _, hit := range visual {
		stamps[fmt.Sprintf("%s:%d", hit.Document, hit.Page)] = hit.TimestampMS
	}
	for i := range rows {
		if stamp, ok := stamps[fmt.Sprintf("%s:%d", rows[i].Document, rows[i].Page)]; ok {
			rows[i].TimestampMS = stamp
		}
	}
}

func visualScoreHits(raw []qdrant.Hit) []score.Hit {
	hits := make([]score.Hit, len(raw))
	for i, hit := range raw {
		hits[i] = score.Hit{Document: hit.Document, Page: hit.Page, Score: hit.Score, Mode: "visual"}
	}
	return hits
}

func textScoreHits(raw []pgstore.Hit, mode string) []score.Hit {
	hits := make([]score.Hit, len(raw))
	for i, hit := range raw {
		hits[i] = score.Hit{Document: hit.Document, Page: hit.Page, Score: hit.Score, Mode: mode}
	}
	return hits
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
