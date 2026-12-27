package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"colpali-injector/internal/colpali"
)

func main() {
	command := "connect"
	args := os.Args[1:]
	if len(args) > 0 {
		command = args[0]
		args = args[1:]
	}
	// One PDF stays on the 90 minute budget. A directory sweep and the
	// full Open RAG bench run until the process exits.
	ctx := context.Background()
	if command != "ingest-dir" && command != "bench" && command != "watch" && command != "mcp" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 90*time.Minute)
		defer cancel()
	}
	var err error
	switch command {
	case "connect":
		err = connect(ctx)
	case "ingest":
		if len(args) != 1 {
			err = fmt.Errorf("ingest requires a pdf path")
		} else {
			err = ingest(ctx, args[0])
		}
	case "ingest-dir":
		if len(args) != 1 {
			err = fmt.Errorf("ingest-dir requires a directory")
		} else {
			err = ingestDir(ctx, args[0])
		}
	case "watch":
		err = watch(ctx)
	case "search":
		err = searchCommand(ctx, args)
	case "mcp":
		err = mcpCommand(ctx)
	case "bench":
		err = bench(ctx)
	case "score":
		err = scoreFile()
	default:
		err = fmt.Errorf("unknown command %q", command)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "injector: %v\n", err)
		os.Exit(1)
	}
}

func connect(ctx context.Context) error {
	base := env("COLPALI_URL", "http://colpali-api:8000")
	client := colpali.New(base)
	health, err := client.Health(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("url: %s\n", base)
	fmt.Printf("health: status=%s model=%s gpu=%s\n", health.Status, health.Model, health.GPU)
	embedding, err := client.EmbedQuery(ctx, "Red Hat OpenShift GPU infrastructure")
	if err != nil {
		return err
	}
	fmt.Printf("query: vectors=%d dimensions=%d duration_ms=%.2f\n",
		embedding.Vectors, embedding.Dimensions, embedding.DurationMS)
	fmt.Println("COLPALI INJECTOR CONNECTED")
	return nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
