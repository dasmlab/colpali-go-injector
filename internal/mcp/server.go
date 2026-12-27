package mcp

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	jsonv2 "encoding/json/v2"

	"colpali-injector/internal/search"
)

type request struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      any            `json:"id"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
}

// Serve reads MCP JSON-RPC messages with Content-Length framing.
func Serve(ctx context.Context, in io.Reader, out io.Writer, engine *search.Engine) error {
	reader := bufio.NewReader(in)
	for {
		body, err := readMessage(reader)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var req request
		if err := jsonv2.Unmarshal(body, &req); err != nil {
			return err
		}
		if req.ID == nil && strings.HasPrefix(req.Method, "notifications/") {
			continue
		}
		result, rpcErr := handle(ctx, engine, req)
		resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if rpcErr != nil {
			resp["error"] = map[string]any{"code": -32000, "message": rpcErr.Error()}
		} else {
			resp["result"] = result
		}
		if err := writeMessage(out, resp); err != nil {
			return err
		}
	}
}

func handle(ctx context.Context, engine *search.Engine, req request) (any, error) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "colpali-mcp", "version": "0.0.4"},
		}, nil
	case "tools/list":
		return map[string]any{
			"tools": []map[string]any{{
				"name":        "search",
				"description": "Search the live index. Returns fused hits with chunk text.",
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"question": map[string]any{"type": "string"},
						"limit":    map[string]any{"type": "integer"},
					},
					"required": []string{"question"},
				},
			}},
		}, nil
	case "tools/call":
		name, _ := req.Params["name"].(string)
		if name != "search" {
			return nil, fmt.Errorf("unknown tool %q", name)
		}
		args, _ := req.Params["arguments"].(map[string]any)
		question, _ := args["question"].(string)
		limit := 5
		switch value := args["limit"].(type) {
		case float64:
			limit = int(value)
		case int:
			limit = value
		}
		lists, err := engine.Search(ctx, question, limit)
		if err != nil {
			return nil, err
		}
		body, err := jsonv2.Marshal(lists.Fused)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"content": []map[string]any{{
				"type": "text",
				"text": string(body),
			}},
		}, nil
	case "ping":
		return map[string]any{}, nil
	default:
		return nil, fmt.Errorf("unknown method %q", req.Method)
	}
}

func readMessage(reader *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, err
			}
			length = n
		}
	}
	if length < 0 {
		return nil, fmt.Errorf("missing Content-Length")
	}
	body := make([]byte, length)
	_, err := io.ReadFull(reader, body)
	return body, err
}

func writeMessage(out io.Writer, payload any) error {
	body, err := jsonv2.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err = out.Write(body)
	return err
}
