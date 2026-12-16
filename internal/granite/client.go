package granite

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	jsonv2 "encoding/json/v2"
)

type Client struct {
	base string
	http *http.Client
}

type embedding struct {
	Dimensions int       `json:"dimensions"`
	Embedding  []float64 `json:"embedding"`
}

func New(base string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *Client) Embed(ctx context.Context, text string) ([]float64, error) {
	body, err := jsonv2.Marshal(struct {
		Text string `json:"text"`
	}{Text: text})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("granite %s: %s", resp.Status, payload)
	}
	var decoded embedding
	if err := jsonv2.Unmarshal(payload, &decoded); err != nil {
		return nil, err
	}
	if decoded.Dimensions != 384 || len(decoded.Embedding) != 384 {
		return nil, fmt.Errorf("granite dimensions %d length %d", decoded.Dimensions, len(decoded.Embedding))
	}
	for _, value := range decoded.Embedding {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("granite returned a non-finite value")
		}
	}
	return decoded.Embedding, nil
}
