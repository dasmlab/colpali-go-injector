package retrieve

import "colpali-injector/benchmarks/score"

// RRF merges best-first hit lists with reciprocal rank fusion.
// k is the rank constant. 60 is the usual default.
func RRF(k int, lists ...[]score.Hit) []score.Hit {
	if k < 1 {
		k = 60
	}
	type acc struct {
		hit   score.Hit
		score float64
	}
	order := make([]pageKey, 0)
	combined := map[pageKey]*acc{}
	for _, list := range lists {
		for rank, hit := range list {
			key := pageKey{hit.Document, hit.Page}
			item, ok := combined[key]
			if !ok {
				hit.Mode = "fused"
				item = &acc{hit: hit}
				combined[key] = item
				order = append(order, key)
			}
			item.score += 1 / float64(k+rank+1)
		}
	}
	hits := make([]score.Hit, 0, len(order))
	for _, key := range order {
		item := combined[key]
		item.hit.Score = item.score
		hits = append(hits, item.hit)
	}
	for i := 1; i < len(hits); i++ {
		item := hits[i]
		j := i
		for j > 0 && hits[j-1].Score < item.Score {
			hits[j] = hits[j-1]
			j--
		}
		hits[j] = item
	}
	return hits
}

type pageKey struct {
	document string
	page     int
}
