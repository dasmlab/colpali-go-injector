package pgstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

type Hit struct {
	Document string
	Page     int
	Score    float64
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

type StoredChunk struct {
	ID      string
	Page    int
	Ordinal int
	Text    string
}

func (s *Store) ReplaceChunks(ctx context.Context, document, sha, source string, chunks []StoredChunk) ([]StoredChunk, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		INSERT INTO documents (id, sha256, source_path)
		VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET sha256 = EXCLUDED.sha256, source_path = EXCLUDED.source_path`,
		document, sha, source); err != nil {
		return nil, fmt.Errorf("document %s: %w", document, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE document_id = $1`, document); err != nil {
		return nil, fmt.Errorf("delete chunks %s: %w", document, err)
	}

	ordinals := map[int]int{}
	stored := make([]StoredChunk, 0, len(chunks))
	for _, chunk := range chunks {
		text := strings.TrimSpace(chunk.Text)
		if text == "" || chunk.Page < 1 {
			continue
		}
		ordinal := ordinals[chunk.Page]
		ordinals[chunk.Page] = ordinal + 1
		id := fmt.Sprintf("%s:%d:%d", document, chunk.Page, ordinal)
		if _, err := tx.Exec(ctx, `
			INSERT INTO chunks (id, document_id, page, ordinal, text_content)
			VALUES ($1, $2, $3, $4, $5)`,
			id, document, chunk.Page, ordinal, text); err != nil {
			return nil, fmt.Errorf("chunk %s: %w", id, err)
		}
		stored = append(stored, StoredChunk{ID: id, Page: chunk.Page, Ordinal: ordinal, Text: text})
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return stored, nil
}

func (s *Store) DeleteDocument(ctx context.Context, document string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE document_id = $1`, document); err != nil {
		return fmt.Errorf("delete chunks %s: %w", document, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM documents WHERE id = $1`, document); err != nil {
		return fmt.Errorf("delete document %s: %w", document, err)
	}
	return tx.Commit(ctx)
}

// PutPageChunk replaces the chunks of one page and leaves the other pages.
// Live ingest uses it so a query can read a frame before the file finishes.
func (s *Store) PutPageChunk(ctx context.Context, document, sha, source string, page int, text string) (StoredChunk, error) {
	text = strings.TrimSpace(text)
	if text == "" || page < 1 {
		return StoredChunk{}, fmt.Errorf("empty chunk for %s page %d", document, page)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return StoredChunk{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO documents (id, sha256, source_path)
		VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET sha256 = EXCLUDED.sha256, source_path = EXCLUDED.source_path`,
		document, sha, source); err != nil {
		return StoredChunk{}, fmt.Errorf("document %s: %w", document, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE document_id = $1 AND page = $2`, document, page); err != nil {
		return StoredChunk{}, fmt.Errorf("delete page chunks %s:%d: %w", document, page, err)
	}
	id := fmt.Sprintf("%s:%d:0", document, page)
	if _, err := tx.Exec(ctx, `
		INSERT INTO chunks (id, document_id, page, ordinal, text_content)
		VALUES ($1, $2, $3, 0, $4)`,
		id, document, page, text); err != nil {
		return StoredChunk{}, fmt.Errorf("chunk %s: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return StoredChunk{}, err
	}
	return StoredChunk{ID: id, Page: page, Ordinal: 0, Text: text}, nil
}

func (s *Store) PageSnippet(ctx context.Context, document string, page int) (string, error) {
	var snippet string
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(string_agg(text_content, E'\n' ORDER BY ordinal), '')
		FROM chunks
		WHERE document_id = $1 AND page = $2`, document, page).Scan(&snippet)
	if err != nil {
		return "", err
	}
	return snippet, nil
}

func (s *Store) SetEmbedding(ctx context.Context, chunkID string, embedding []float64) error {
	if len(embedding) != 384 {
		return fmt.Errorf("embedding length %d, want 384", len(embedding))
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE chunks SET embedding = $1::vector
		WHERE id = $2`,
		vectorLiteral(embedding), chunkID)
	if err != nil {
		return fmt.Errorf("embedding %s: %w", chunkID, err)
	}
	return nil
}

func (s *Store) SearchDense(ctx context.Context, embedding []float64, limit int) ([]Hit, error) {
	if len(embedding) != 384 {
		return nil, fmt.Errorf("embedding length %d, want 384", len(embedding))
	}
	rows, err := s.pool.Query(ctx, `
		SELECT document_id, page, MAX(1 - (embedding <=> $1::vector)) AS score
		FROM chunks
		WHERE embedding IS NOT NULL
		GROUP BY document_id, page
		ORDER BY score DESC
		LIMIT $2`, vectorLiteral(embedding), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanHits(rows)
}

func vectorLiteral(values []float64) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = fmt.Sprintf("%g", value)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func (s *Store) Search(ctx context.Context, query string, limit int) ([]Hit, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT document_id, page, MAX(score) AS score
		FROM (
			SELECT document_id, page,
			       ts_rank(to_tsvector('english', text_content), plainto_tsquery('english', $1)) AS score
			FROM chunks
			WHERE to_tsvector('english', text_content) @@ plainto_tsquery('english', $1)
		) ranked
		GROUP BY document_id, page
		ORDER BY score DESC
		LIMIT $2`, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanHits(rows)
}

func scanHits(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]Hit, error) {
	var hits []Hit
	for rows.Next() {
		var hit Hit
		if err := rows.Scan(&hit.Document, &hit.Page, &hit.Score); err != nil {
			return nil, err
		}
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}
