package docling

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	jsonv2 "encoding/json/v2"
)

type Client struct {
	base string
	http *http.Client
}

type Chunk struct {
	Page  int    `json:"page"`
	Text  string `json:"text"`
	Label string `json:"label"`
}

type response struct {
	Document string  `json:"document"`
	Chunks   []Chunk `json:"chunks"`
}

func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	default:
		return "application/pdf"
	}
}

func New(base string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: 180 * time.Second},
	}
}

func (c *Client) Chunk(ctx context.Context, filename string, body []byte) ([]Chunk, error) {
	name := path.Base(filename)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/chunk", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType(name))
	req.Header.Set("X-Filename", name)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("docling %s: %s", resp.Status, payload)
	}
	var decoded response
	if err := jsonv2.Unmarshal(payload, &decoded); err != nil {
		return nil, err
	}
	for _, chunk := range decoded.Chunks {
		if chunk.Page < 1 || strings.TrimSpace(chunk.Text) == "" {
			return nil, fmt.Errorf("docling returned an empty chunk for %s", name)
		}
	}
	return decoded.Chunks, nil
}
