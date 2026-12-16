package main

import (
	"bufio"
	"context"
	"fmt"
	"os"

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
	vectors := qdrant.New(env("QDRANT_URL", "http://qdrant:6333"))
	textStore, err := pgstore.Open(ctx, env("DATABASE_URL", "postgres://colpali:colpali@colpali-pg:5432/colpali?sslmode=disable"))
	if err != nil {
		return err
	}
	defer textStore.Close()

	var visualRecall, textRecall, denseRecall, fusedRecall float64
	var visualMRR, textMRR, denseMRR, fusedMRR float64
	var visualNDCG, textNDCG, denseNDCG, fusedNDCG float64
	for _, question := range questions {
		embedding, err := colpaliClient.EmbedQuery(ctx, question.Text)
		if err != nil {
			return fmt.Errorf("%s: %w", question.ID, err)
		}
		visualRaw, err := vectors.Query(ctx, embedding.Embeddings, 10)
		if err != nil {
			return fmt.Errorf("%s visual: %w", question.ID, err)
		}
		textRaw, err := textStore.Search(ctx, question.Text, 10)
		if err != nil {
			return fmt.Errorf("%s text: %w", question.ID, err)
		}
		denseVector, err := graniteClient.Embed(ctx, question.Text)
		if err != nil {
			return fmt.Errorf("%s dense: %w", question.ID, err)
		}
		denseRaw, err := textStore.SearchDense(ctx, denseVector, 10)
		if err != nil {
			return fmt.Errorf("%s dense search: %w", question.ID, err)
		}
		visual := toHits(visualRaw, "visual")
		text := textHits(textRaw)
		dense := textHits(denseRaw)
		fused := retrieve.RRF(60, visual, text, dense)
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
		fmt.Printf("%s visual=%s text=%s dense=%s fused=%s\n", question.ID, top(visual), top(text), top(dense), top(fused))
	}
	n := float64(len(questions))
	fmt.Printf("mode    recall@5  mrr     ndcg@5\n")
	fmt.Printf("visual  %.3f     %.3f   %.3f\n", visualRecall/n, visualMRR/n, visualNDCG/n)
	fmt.Printf("text    %.3f     %.3f   %.3f\n", textRecall/n, textMRR/n, textNDCG/n)
	fmt.Printf("dense   %.3f     %.3f   %.3f\n", denseRecall/n, denseMRR/n, denseNDCG/n)
	fmt.Printf("fused   %.3f     %.3f   %.3f\n", fusedRecall/n, fusedMRR/n, fusedNDCG/n)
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

func textHits(raw []pgstore.Hit) []score.Hit {
	hits := make([]score.Hit, len(raw))
	for i, hit := range raw {
		hits[i] = score.Hit{Document: hit.Document, Page: hit.Page, Score: hit.Score, Mode: "text"}
	}
	return hits
}

func top(hits []score.Hit) string {
	if len(hits) == 0 {
		return "none"
	}
	return fmt.Sprintf("%s#%d", hits[0].Document, hits[0].Page)
}
