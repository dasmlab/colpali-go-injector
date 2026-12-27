package qdrant

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	jsonv2 "encoding/json/v2"
)

type Client struct {
	base       string
	collection string
	http       *http.Client
}

type Hit struct {
	Document    string
	Page        int
	Score       float64
	TimestampMS *int
}

func New(base string) *Client {
	return NewCollection(base, "pages")
}

func NewCollection(base, collection string) *Client {
	if collection == "" {
		collection = "pages"
	}
	return &Client{
		base:       strings.TrimRight(base, "/"),
		collection: collection,
		http:       &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *Client) Upsert(ctx context.Context, id string, vectors [][]float64, document string, page int, sha, model string, timestampMS *int) error {
	payload := map[string]any{
		"document_id": document,
		"page":        page,
		"sha256":      sha,
		"model":       model,
	}
	if timestampMS != nil {
		payload["timestamp_ms"] = *timestampMS
	}
	body, err := jsonv2.Marshal(map[string]any{
		"points": []map[string]any{{
			"id":      id,
			"vector":  vectors,
			"payload": payload,
		}},
	})
	if err != nil {
		return err
	}
	var result struct {
		Status string `json:"status"`
	}
	return c.do(ctx, http.MethodPut, "/collections/"+c.collection+"/points?wait=true", body, &result)
}

func (c *Client) DeleteDocument(ctx context.Context, document string) error {
	body, err := jsonv2.Marshal(map[string]any{
		"filter": map[string]any{
			"must": []map[string]any{{
				"key":   "document_id",
				"match": map[string]any{"value": document},
			}},
		},
	})
	if err != nil {
		return err
	}
	var result struct {
		Status string `json:"status"`
	}
	return c.do(ctx, http.MethodPost, "/collections/"+c.collection+"/points/delete?wait=true", body, &result)
}

func (c *Client) Query(ctx context.Context, vectors [][]float64, limit int) ([]Hit, error) {
	body, err := jsonv2.Marshal(map[string]any{
		"query":       vectors,
		"limit":       limit,
		"with_payload": true,
	})
	if err != nil {
		return nil, err
	}
	var result struct {
		Result struct {
			Points []struct {
				Score   float64 `json:"score"`
				Payload struct {
					DocumentID  string   `json:"document_id"`
					Page        float64  `json:"page"`
					TimestampMS *float64 `json:"timestamp_ms"`
				} `json:"payload"`
			} `json:"points"`
		} `json:"result"`
	}
	if err := c.do(ctx, http.MethodPost, "/collections/"+c.collection+"/points/query", body, &result); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(result.Result.Points))
	for _, point := range result.Result.Points {
		hit := Hit{
			Document: point.Payload.DocumentID,
			Page:     int(point.Payload.Page),
			Score:    point.Score,
		}
		if point.Payload.TimestampMS != nil {
			value := int(*point.Payload.TimestampMS)
			hit.TimestampMS = &value
		}
		hits = append(hits, hit)
	}
	return hits, nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, dest any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		snippet := string(payload)
		if len(snippet) > 400 {
			snippet = snippet[:400]
		}
		return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, snippet)
	}
	if dest == nil || len(payload) == 0 {
		return nil
	}
	if err := jsonv2.Unmarshal(payload, dest); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}
