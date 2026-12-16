// Docs2DB comparison uses the same Hit list. An external run drops
// benchmarks/results/docs2db.jsonl with one JSON object per question:
// {"id","hits":[{"document","page","score"}]}. The scorer does not call Docs2DB.
package score

import "math"

// Hit is one ranked retrieval result. Lists passed to the metrics are best-first.
type Hit struct {
	Document string  `json:"document"`
	Page     int     `json:"page"`
	Score    float64 `json:"score"`
	Mode     string  `json:"mode,omitempty"`
}

// PageRef is a 1-based page inside a document.
type PageRef struct {
	Document string `json:"document"`
	Page     int    `json:"page"`
}

// Question is one JSON object from benchmarks/fixtures/questions.jsonl.
type Question struct {
	ID            string    `json:"id"`
	Text          string    `json:"text"`
	RelevantPages []PageRef `json:"relevant_pages"`
}

type pageKey struct {
	document string
	page     int
}

func relevantSet(relevant []PageRef) map[pageKey]struct{} {
	set := make(map[pageKey]struct{}, len(relevant))
	for _, ref := range relevant {
		set[pageKey{ref.Document, ref.Page}] = struct{}{}
	}
	return set
}

func topK(ranked []Hit, k int) []Hit {
	if k > len(ranked) {
		k = len(ranked)
	}
	return ranked[:k]
}

// RecallAtK is the fraction of unique relevant pages present in the first k hits.
// Relevance is binary: document and page must both match. k < 1 or an empty
// ranked list returns 0.
func RecallAtK(relevant []PageRef, ranked []Hit, k int) float64 {
	if k < 1 || len(ranked) == 0 || len(relevant) == 0 {
		return 0
	}
	gold := relevantSet(relevant)
	if len(gold) == 0 {
		return 0
	}
	found := make(map[pageKey]struct{})
	for _, hit := range topK(ranked, k) {
		key := pageKey{hit.Document, hit.Page}
		if _, ok := gold[key]; ok {
			found[key] = struct{}{}
		}
	}
	return float64(len(found)) / float64(len(gold))
}

// MRR is the reciprocal rank of the first hit whose document and page match a
// relevant page. An empty ranked list, or no match, returns 0.
func MRR(relevant []PageRef, ranked []Hit) float64 {
	if len(ranked) == 0 || len(relevant) == 0 {
		return 0
	}
	gold := relevantSet(relevant)
	for i, hit := range ranked {
		if _, ok := gold[pageKey{hit.Document, hit.Page}]; ok {
			return 1 / float64(i+1)
		}
	}
	return 0
}

// NDCGAtK is normalized discounted cumulative gain at k with binary relevance.
// A matching document and page has gain 1, and each relevant page counts once.
// k < 1 or an empty ranked list returns 0.
func NDCGAtK(relevant []PageRef, ranked []Hit, k int) float64 {
	if k < 1 || len(ranked) == 0 || len(relevant) == 0 {
		return 0
	}
	gold := relevantSet(relevant)
	if len(gold) == 0 {
		return 0
	}
	seen := make(map[pageKey]struct{})
	var dcg float64
	for i, hit := range topK(ranked, k) {
		key := pageKey{hit.Document, hit.Page}
		if _, ok := gold[key]; !ok {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		dcg += 1 / math.Log2(float64(i+2))
	}
	ideal := k
	if ideal > len(gold) {
		ideal = len(gold)
	}
	var idcg float64
	for i := 0; i < ideal; i++ {
		idcg += 1 / math.Log2(float64(i+2))
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}
