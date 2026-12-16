package colpali

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	jsonv2 "encoding/json/v2"
)

type Client struct {
	base string
	http *http.Client
}

type Health struct {
	Status string `json:"status"`
	Model  string `json:"model"`
	Device string `json:"device"`
	GPU    string `json:"gpu"`
}

type Embedding struct {
	Model      string      `json:"model"`
	Type       string      `json:"type"`
	Vectors    int         `json:"vectors"`
	Dimensions int         `json:"dimensions"`
	DurationMS float64     `json:"duration_ms"`
	Embeddings [][]float64 `json:"embeddings"`
}

func New(base string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: 180 * time.Second},
	}
}

func (c *Client) Health(ctx context.Context) (Health, error) {
	var health Health
	if err := c.getJSON(ctx, "/health", &health); err != nil {
		return Health{}, err
	}
	if health.Status != "ready" {
		return health, fmt.Errorf("health status %q", health.Status)
	}
	return health, nil
}

func (c *Client) EmbedImage(ctx context.Context, image []byte) (Embedding, error) {
	var embedding Embedding
	if err := c.postJSON(ctx, "/v1/embed/image", "application/octet-stream", image, &embedding); err != nil {
		return Embedding{}, err
	}
	if err := embedding.Validate(); err != nil {
		return Embedding{}, err
	}
	return embedding, nil
}

func (c *Client) EmbedQuery(ctx context.Context, text string) (Embedding, error) {
	body, err := jsonv2.Marshal(struct {
		Text string `json:"text"`
	}{Text: text})
	if err != nil {
		return Embedding{}, err
	}
	var embedding Embedding
	err = c.postJSON(ctx, "/v1/embed/query", "application/json", body, &embedding)
	if err != nil {
		return Embedding{}, err
	}
	if err := embedding.Validate(); err != nil {
		return Embedding{}, err
	}
	return embedding, nil
}

func (e Embedding) Validate() error {
	if e.Dimensions != 128 {
		return fmt.Errorf("dimensions = %d, want 128", e.Dimensions)
	}
	if e.Vectors <= 0 || len(e.Embeddings) != e.Vectors {
		return fmt.Errorf("vectors = %d, embeddings = %d", e.Vectors, len(e.Embeddings))
	}
	for i, row := range e.Embeddings {
		if len(row) != e.Dimensions {
			return fmt.Errorf("row %d length = %d, want %d", i, len(row), e.Dimensions)
		}
		for _, value := range row {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return fmt.Errorf("row %d contains a non-finite value", i)
			}
		}
	}
	return nil
}

func (c *Client) getJSON(ctx context.Context, path string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, dest)
}

func (c *Client) postJSON(ctx context.Context, path, contentType string, body []byte, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/octet-stream")
	return c.do(req, dest)
}

func (c *Client) do(req *http.Request, dest any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		snippet := string(payload)
		if len(snippet) > 400 {
			snippet = snippet[:400]
		}
		return fmt.Errorf("%s %s: %s: %s", req.Method, req.URL.Path, resp.Status, snippet)
	}
	if strings.Contains(resp.Header.Get("Content-Type"), "application/octet-stream") {
		embedding, ok := dest.(*Embedding)
		if !ok {
			return fmt.Errorf("decode %s: float32 response", req.URL.Path)
		}
		return decodeFloat32(resp.Header, payload, embedding)
	}
	if err := jsonv2.Unmarshal(payload, dest); err != nil {
		return fmt.Errorf("decode %s: %w", req.URL.Path, err)
	}
	return nil
}

func decodeFloat32(header http.Header, payload []byte, dest *Embedding) error {
	vectors, err := strconv.Atoi(header.Get("X-Vectors"))
	if err != nil {
		return fmt.Errorf("X-Vectors: %w", err)
	}
	dimensions, err := strconv.Atoi(header.Get("X-Dimensions"))
	if err != nil {
		return fmt.Errorf("X-Dimensions: %w", err)
	}
	if vectors <= 0 || dimensions != 128 || len(payload) != vectors*dimensions*4 {
		return fmt.Errorf("float32 body %d bytes for %d x %d", len(payload), vectors, dimensions)
	}
	duration, err := strconv.ParseFloat(header.Get("X-Duration-Ms"), 64)
	if err != nil {
		return fmt.Errorf("X-Duration-Ms: %w", err)
	}
	dest.Model = header.Get("X-Model")
	dest.Type = header.Get("X-Type")
	dest.Vectors = vectors
	dest.Dimensions = dimensions
	dest.DurationMS = duration
	dest.Embeddings = make([][]float64, vectors)
	for i := range vectors {
		row := make([]float64, dimensions)
		for j := range dimensions {
			offset := (i*dimensions + j) * 4
			row[j] = float64(math.Float32frombits(binary.LittleEndian.Uint32(payload[offset : offset+4])))
		}
		dest.Embeddings[i] = row
	}
	return nil
}
