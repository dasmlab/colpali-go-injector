package main

import (
	"context"
	"fmt"
	"os"

	jsonv2 "encoding/json/v2"

	"colpali-injector/internal/mcp"
	"colpali-injector/internal/search"
)

func mcpCommand(ctx context.Context) error {
	engine, err := search.Open(ctx)
	if err != nil {
		return err
	}
	defer engine.Close()
	return mcp.Serve(ctx, os.Stdin, os.Stdout, engine)
}

func searchCommand(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("search requires a question")
	}
	limit := 5
	engine, err := search.Open(ctx)
	if err != nil {
		return err
	}
	defer engine.Close()
	lists, err := engine.Search(ctx, args[0], limit)
	if err != nil {
		return err
	}
	if os.Getenv("SEARCH_JSON") == "1" {
		body, err := jsonv2.Marshal(lists)
		if err != nil {
			return err
		}
		fmt.Println(string(body))
		return nil
	}
	fmt.Printf("visual=%s\n", topRow(lists.Visual))
	fmt.Printf("text=%s\n", topRow(lists.Text))
	fmt.Printf("dense=%s\n", topRow(lists.Dense))
	fmt.Printf("fused=%s\n", topRow(lists.Fused))
	for _, row := range lists.Fused {
		stamp := ""
		if row.TimestampMS != nil {
			stamp = fmt.Sprintf(" timestamp_ms=%d", *row.TimestampMS)
		}
		fmt.Printf("hit document=%s page=%d%s score=%.4f snippet=%q\n", row.Document, row.Page, stamp, row.Score, clipSnippet(row.Snippet))
	}
	return nil
}

func topRow(rows []search.Row) string {
	if len(rows) == 0 {
		return "none"
	}
	return fmt.Sprintf("%s#%d", rows[0].Document, rows[0].Page)
}

func clipSnippet(text string) string {
	if len(text) > 120 {
		return text[:120]
	}
	return text
}
