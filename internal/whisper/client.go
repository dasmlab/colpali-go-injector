package whisper

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	jsonv2 "encoding/json/v2"
)

type Client struct {
	base string
	http *http.Client
}

type Segment struct {
	StartMS int    `json:"start_ms"`
	EndMS   int    `json:"end_ms"`
	Text    string `json:"text"`
}

type response struct {
	Segments []Segment `json:"segments"`
}

func New(base string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: 180 * time.Second},
	}
}

func (c *Client) Transcribe(ctx context.Context, wavPath string) ([]Segment, error) {
	body, err := os.ReadFile(wavPath)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/transcribe", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "audio/wav")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("whisper %s: %s", resp.Status, payload)
	}
	var decoded response
	if err := jsonv2.Unmarshal(payload, &decoded); err != nil {
		return nil, err
	}
	return decoded.Segments, nil
}
