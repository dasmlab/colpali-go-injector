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

func (s *Store) UpsertPage(ctx context.Context, document, sha, source string, page int, text string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO documents (id, sha256, source_path)
		VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET sha256 = EXCLUDED.sha256, source_path = EXCLUDED.source_path`,
		document, sha, source)
	if err != nil {
		return fmt.Errorf("document %s: %w", document, err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO chunks (id, document_id, page, text_content)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET text_content = EXCLUDED.text_content`,
		fmt.Sprintf("%s:%d", document, page), document, page, text)
	if err != nil {
		return fmt.Errorf("chunk %s page %d: %w", document, page, err)
	}
	return nil
}

func (s *Store) SetEmbedding(ctx context.Context, document string, page int, embedding []float64) error {
	if len(embedding) != 384 {
		return fmt.Errorf("embedding length %d, want 384", len(embedding))
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE chunks SET embedding = $1::vector
		WHERE id = $2`,
		vectorLiteral(embedding), fmt.Sprintf("%s:%d", document, page))
	if err != nil {
		return fmt.Errorf("embedding %s page %d: %w", document, page, err)
	}
	return nil
}

func (s *Store) SearchDense(ctx context.Context, embedding []float64, limit int) ([]Hit, error) {
	if len(embedding) != 384 {
		return nil, fmt.Errorf("embedding length %d, want 384", len(embedding))
	}
	rows, err := s.pool.Query(ctx, `
		SELECT document_id, page, 1 - (embedding <=> $1::vector) AS score
		FROM chunks
		WHERE embedding IS NOT NULL
		ORDER BY embedding <=> $1::vector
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
		SELECT document_id, page,
		       ts_rank(to_tsvector('english', text_content), plainto_tsquery('english', $1)) AS score
		FROM chunks
		WHERE to_tsvector('english', text_content) @@ plainto_tsquery('english', $1)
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
