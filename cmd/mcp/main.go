package main

import (
	"context"
	"fmt"
	"os"

	"colpali-injector/internal/mcp"
	"colpali-injector/internal/search"
)

func main() {
	ctx := context.Background()
	engine, err := search.Open(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "colpali-mcp: %v\n", err)
		os.Exit(1)
	}
	defer engine.Close()
	if err := mcp.Serve(ctx, os.Stdin, os.Stdout, engine); err != nil {
		fmt.Fprintf(os.Stderr, "colpali-mcp: %v\n", err)
		os.Exit(1)
	}
}
