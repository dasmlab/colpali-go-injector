package main

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os"
	"sort"
	"time"

	jsonv2 "encoding/json/v2"

	"colpali-injector/benchmarks/score"
	"colpali-injector/internal/colpali"
	"colpali-injector/internal/granite"
	"colpali-injector/internal/pgstore"
	"colpali-injector/internal/qdrant"
	"colpali-injector/internal/retrieve"
)

func bench(ctx context.Context) error {
	questions, err := loadQuestions(env("QUESTIONS", "/fixtures/questions.jsonl"))
	if err != nil {
		return err
	}
	colpaliClient := colpali.New(env("COLPALI_URL", "http://colpali-gateway:8000"))
	graniteClient := granite.New(env("GRANITE_URL", "http://granite:8080"))
	vectors := qdrant.NewCollection(env("QDRANT_URL", "http://qdrant:6333"), env("QDRANT_COLLECTION", "pages"))
	textStore, err := pgstore.Open(ctx, env("DATABASE_URL", "postgres://colpali:colpali@colpali-pg:5432/colpali?sslmode=disable"))
	if err != nil {
		return err
	}
	defer textStore.Close()

	var visualRecall, textRecall, denseRecall, fusedRecall float64
	var visualMRR, textMRR, denseMRR, fusedMRR float64
	var visualNDCG, textNDCG, denseNDCG, fusedNDCG float64
	var visualMS, textMS, denseMS, fusedMS []float64
	var lines []storedQuestion
	for _, question := range questions {
		visualStarted := time.Now()
		embedding, err := colpaliClient.EmbedQuery(ctx, question.Text)
		if err != nil {
			return fmt.Errorf("%s: %w", question.ID, err)
		}
		visualRaw, err := vectors.Query(ctx, embedding.Embeddings, 10)
		if err != nil {
			return fmt.Errorf("%s visual: %w", question.ID, err)
		}
		visualDur := time.Since(visualStarted)

		textStarted := time.Now()
		textRaw, err := textStore.Search(ctx, question.Text, 10)
		if err != nil {
			return fmt.Errorf("%s text: %w", question.ID, err)
		}
		textDur := time.Since(textStarted)

		denseStarted := time.Now()
		denseVector, err := graniteClient.Embed(ctx, question.Text)
		if err != nil {
			return fmt.Errorf("%s dense: %w", question.ID, err)
		}
		denseRaw, err := textStore.SearchDense(ctx, denseVector, 10)
		if err != nil {
			return fmt.Errorf("%s dense search: %w", question.ID, err)
		}
		denseDur := time.Since(denseStarted)

		visual := toHits(visualRaw, "visual")
		text := textHits(textRaw, "text")
		dense := textHits(denseRaw, "dense")
		fusedStarted := time.Now()
		fused := retrieve.RRF(60, visual, text, dense)
		fusedDur := visualDur + textDur + denseDur + time.Since(fusedStarted)
		visualRecall += score.RecallAtK(question.RelevantPages, visual, 5)
		textRecall += score.RecallAtK(question.RelevantPages, text, 5)
		denseRecall += score.RecallAtK(question.RelevantPages, dense, 5)
		fusedRecall += score.RecallAtK(question.RelevantPages, fused, 5)
		visualMRR += score.MRR(question.RelevantPages, visual)
		textMRR += score.MRR(question.RelevantPages, text)
		denseMRR += score.MRR(question.RelevantPages, dense)
		fusedMRR += score.MRR(question.RelevantPages, fused)
		visualNDCG += score.NDCGAtK(question.RelevantPages, visual, 5)
		textNDCG += score.NDCGAtK(question.RelevantPages, text, 5)
		denseNDCG += score.NDCGAtK(question.RelevantPages, dense, 5)
		fusedNDCG += score.NDCGAtK(question.RelevantPages, fused, 5)
		visualMS = append(visualMS, visualDur.Seconds()*1000)
		textMS = append(textMS, textDur.Seconds()*1000)
		denseMS = append(denseMS, denseDur.Seconds()*1000)
		fusedMS = append(fusedMS, fusedDur.Seconds()*1000)
		lines = append(lines,
			storedQuestion{ID: question.ID, Mode: "visual", Hits: storedHits(visual)},
			storedQuestion{ID: question.ID, Mode: "text", Hits: storedHits(text)},
			storedQuestion{ID: question.ID, Mode: "dense", Hits: storedHits(dense)},
			storedQuestion{ID: question.ID, Mode: "fused", Hits: storedHits(fused)},
		)
		fmt.Printf("%s visual=%s text=%s dense=%s fused=%s\n", question.ID, top(visual), top(text), top(dense), top(fused))
	}
	n := float64(len(questions))
	fmt.Printf("mode    recall@5  mrr     ndcg@5\n")
	fmt.Printf("visual  %.3f     %.3f   %.3f\n", visualRecall/n, visualMRR/n, visualNDCG/n)
	fmt.Printf("text    %.3f     %.3f   %.3f\n", textRecall/n, textMRR/n, textNDCG/n)
	fmt.Printf("dense   %.3f     %.3f   %.3f\n", denseRecall/n, denseMRR/n, denseNDCG/n)
	fmt.Printf("fused   %.3f     %.3f   %.3f\n", fusedRecall/n, fusedMRR/n, fusedNDCG/n)
	fmt.Printf("latency_ms p50 p95\n")
	fmt.Printf("visual  %.0f %.0f\n", percentile(visualMS, 0.50), percentile(visualMS, 0.95))
	fmt.Printf("text    %.0f %.0f\n", percentile(textMS, 0.50), percentile(textMS, 0.95))
	fmt.Printf("dense   %.0f %.0f\n", percentile(denseMS, 0.50), percentile(denseMS, 0.95))
	fmt.Printf("fused   %.0f %.0f\n", percentile(fusedMS, 0.50), percentile(fusedMS, 0.95))
	if path := os.Getenv("RESULTS"); path != "" {
		if err := writeHits(path, lines); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", path)
	}
	fmt.Println("BENCHMARK SCORED")
	return nil
}

func loadQuestions(path string) ([]score.Question, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var questions []score.Question
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var question score.Question
		if err := jsonv2.Unmarshal(line, &question); err != nil {
			return nil, err
		}
		questions = append(questions, question)
	}
	return questions, scanner.Err()
}

func toHits(raw []qdrant.Hit, mode string) []score.Hit {
	hits := make([]score.Hit, len(raw))
	for i, hit := range raw {
		hits[i] = score.Hit{Document: hit.Document, Page: hit.Page, Score: hit.Score, Mode: mode}
	}
	return hits
}

func textHits(raw []pgstore.Hit, mode string) []score.Hit {
	hits := make([]score.Hit, len(raw))
	for i, hit := range raw {
		hits[i] = score.Hit{Document: hit.Document, Page: hit.Page, Score: hit.Score, Mode: mode}
	}
	return hits
}

type storedHit struct {
	Document string  `json:"document"`
	Page     int     `json:"page"`
	Score    float64 `json:"score"`
}

type storedQuestion struct {
	ID   string      `json:"id"`
	Mode string      `json:"mode,omitempty"`
	Hits []storedHit `json:"hits"`
}

func storedHits(hits []score.Hit) []storedHit {
	out := make([]storedHit, len(hits))
	for i, hit := range hits {
		out[i] = storedHit{Document: hit.Document, Page: hit.Page, Score: hit.Score}
	}
	return out
}

func writeHits(path string, lines []storedQuestion) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	for _, line := range lines {
		body, err := jsonv2.Marshal(line)
		if err != nil {
			return err
		}
		if _, err := file.Write(append(body, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	ordered := append([]float64(nil), values...)
	sort.Float64s(ordered)
	index := int(math.Ceil(p*float64(len(ordered)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(ordered) {
		index = len(ordered) - 1
	}
	return ordered[index]
}

func scoreFile() error {
	questions, err := loadQuestions(env("QUESTIONS", "/fixtures/questions.jsonl"))
	if err != nil {
		return err
	}
	path := env("HITS", "")
	if path == "" {
		return fmt.Errorf("HITS is empty")
	}
	byID, err := loadStored(path)
	if err != nil {
		return err
	}
	var recall, mrr, ndcg float64
	for _, question := range questions {
		hits, ok := byID[question.ID]
		if !ok {
			return fmt.Errorf("no hits for %s", question.ID)
		}
		ranked := make([]score.Hit, len(hits))
		for i, hit := range hits {
			ranked[i] = score.Hit{Document: hit.Document, Page: hit.Page, Score: hit.Score}
		}
		recall += score.RecallAtK(question.RelevantPages, ranked, 5)
		mrr += score.MRR(question.RelevantPages, ranked)
		ndcg += score.NDCGAtK(question.RelevantPages, ranked, 5)
		fmt.Printf("%s top=%s\n", question.ID, top(ranked))
	}
	n := float64(len(questions))
	fmt.Printf("mode    recall@5  mrr     ndcg@5\n")
	fmt.Printf("docs2db %.3f     %.3f   %.3f\n", recall/n, mrr/n, ndcg/n)
	fmt.Println("DOCS2DB SCORED")
	return nil
}

func loadStored(path string) (map[string][]storedHit, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	found := map[string][]storedHit{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 4<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var stored storedQuestion
		if err := jsonv2.Unmarshal(line, &stored); err != nil {
			return nil, err
		}
		if stored.Mode != "" && stored.Mode != "fused" && stored.Mode != "docs2db" {
			continue
		}
		found[stored.ID] = stored.Hits
	}
	return found, scanner.Err()
}

func top(hits []score.Hit) string {
	if len(hits) == 0 {
		return "none"
	}
	return fmt.Sprintf("%s#%d", hits[0].Document, hits[0].Page)
}
