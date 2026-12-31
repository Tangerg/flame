package agentmemory

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

// BM25 smooths inverse document frequency so a term in every document keeps a positive weight.
const bm25Smoothing = 0.5

const searchOverfetch = 3

// Query compares one search text with a corpus in a single embedding space.
type Query struct {
	Text       string
	Vector     []float32
	Embeddings map[string][]float32
}

func (q Query) Rank(items []Item, topK int) []Item {
	if topK <= 0 || len(items) == 0 {
		return nil
	}
	scores := make([]float64, len(items))
	scoreKeywords(q.Text, items, scores)
	order := ranked(scores)
	if norm := vectorNorm(q.Vector); norm > 0 {
		for i := range items {
			scores[i] = cosineSim(q.Vector, norm, q.Embeddings[items[i].Content()])
		}
		semantic := ranked(scores)
		switch {
		case len(order) == 0:
			order = semantic
		case len(semantic) > 0:
			order = fuseByRank(items, order, semantic, topK*searchOverfetch)
		}
	}
	out := make([]Item, min(topK, len(order)))
	for i := range out {
		out[i] = items[order[i]]
	}
	return out
}

func scoreKeywords(query string, items []Item, scores []float64) {
	terms := tokenize(query)
	if len(terms) == 0 {
		return
	}
	contents := make([]string, len(items))
	for i := range items {
		contents[i] = strings.ToLower(items[i].Content())
	}
	// The weight is known only after counting every document with this term.
	hits := make([]int, 0, len(items))
	for _, term := range terms {
		hits = hits[:0]
		for i, content := range contents {
			if strings.Contains(content, term) {
				hits = append(hits, i)
			}
		}
		if len(hits) == 0 {
			continue
		}
		weight := math.Log(1 + (float64(len(items)-len(hits))+bm25Smoothing)/(float64(len(hits))+bm25Smoothing))
		for _, i := range hits {
			scores[i] += weight
		}
	}
}

func ranked(scores []float64) []int {
	order := make([]int, 0, len(scores))
	for i, score := range scores {
		if score > 0 {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(scores[b], scores[a]) })
	return order
}

func fuseByRank(items []Item, keyword, semantic []int, limit int) []int {
	const rrfK = 60.0
	scores := make([]float64, len(items))
	var order []int
	for _, list := range [][]int{keyword, semantic} {
		for rank, i := range list[:min(len(list), limit)] {
			if scores[i] == 0 {
				order = append(order, i)
			}
			scores[i] += 1.0 / (rrfK + float64(rank+1))
		}
	}
	slices.SortFunc(order, func(a, b int) int {
		if d := cmp.Compare(scores[b], scores[a]); d != 0 {
			return d
		}
		return cmp.Compare(items[a].ID().String(), items[b].ID().String())
	})
	return order
}

func vectorNorm(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

func cosineSim(query []float32, qn float64, v []float32) float64 {
	if len(v) != len(query) {
		return 0
	}
	var dot, vn float64
	for i := range query {
		dot += float64(query[i]) * float64(v[i])
		vn += float64(v[i]) * float64(v[i])
	}
	vn = math.Sqrt(vn)
	if vn == 0 {
		return 0
	}
	return dot / (qn * vn)
}

func tokenize(text string) []string {
	seen := make(map[string]struct{})
	var terms []string
	add := func(term string) {
		if _, duplicate := seen[term]; !duplicate {
			seen[term] = struct{}{}
			terms = append(terms, term)
		}
	}
	var word []rune
	segmented := false
	flush := func() {
		if segmented {
			// Unspaced scripts need partial phrase matches; treating the whole
			// question as one term makes the lexical fallback an exact sentence lookup.
			if len(word) == 1 {
				add(string(word))
			}
			for index := 0; index+1 < len(word); index++ {
				add(string(word[index : index+2]))
			}
		} else if len(word) >= 2 {
			add(string(word))
		}
		word = word[:0]
	}
	for _, character := range strings.ToLower(text) {
		if !unicode.IsLetter(character) && !unicode.IsNumber(character) {
			flush()
			continue
		}
		current := unicode.Is(unicode.Han, character) || unicode.Is(unicode.Hiragana, character) || unicode.Is(unicode.Katakana, character)
		if len(word) > 0 && current != segmented {
			flush()
		}
		segmented = current
		word = append(word, character)
	}
	flush()
	return terms
}
