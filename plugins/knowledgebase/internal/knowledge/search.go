package knowledge

import (
	"cmp"
	"iter"
	"math"
	"slices"
)

type Match struct {
	Document Header         `json:"document"`
	Chunk    int            `json:"chunk"`
	Start    SourcePosition `json:"start"`
	Text     string         `json:"text"`
	Score    float64        `json:"score"`
}

// Ranking keeps only the best chunk addresses. The store resolves their text
// from the same snapshot as the vectors.
type Ranking struct {
	space string
	query []float32
	norm  float64
	limit int
	hits  []Hit
}

type Hit struct {
	ID    string
	index int
	score float64
}

func NewRanking(space string, query []float32, limit int) (*Ranking, error) {
	norm := vectorNorm(query)
	if norm == 0 {
		return nil, ErrInvalidIndex
	}
	return &Ranking{space: space, query: query, norm: norm, limit: limit, hits: make([]Hit, 0, limit+1)}, nil
}

func (r *Ranking) Add(id, space string, chunks int, vectors []float32) error {
	if space != r.space {
		return ErrEmbeddingSpace
	}
	width := len(r.query)
	if chunks < 1 || chunks > MaxChunks || len(vectors) != width*chunks {
		return ErrInvalidIndex
	}
	for i := range chunks {
		vector := vectors[i*width : (i+1)*width]
		norm := vectorNorm(vector)
		if norm == 0 {
			return ErrInvalidIndex
		}
		var dot float64
		for j, value := range vector {
			dot += float64(value) * float64(r.query[j])
		}
		if dot <= 0 {
			continue
		}
		hit := Hit{ID: id, index: i, score: min(1, dot/(r.norm*norm))}
		pos, _ := slices.BinarySearchFunc(r.hits, hit, compareHits)
		if pos < r.limit {
			r.hits = slices.Insert(r.hits, pos, hit)
			r.hits = r.hits[:min(len(r.hits), r.limit)]
		}
	}
	return nil
}

func compareHits(a, b Hit) int {
	if order := cmp.Compare(b.score, a.score); order != 0 {
		return order
	}
	if order := cmp.Compare(a.ID, b.ID); order != 0 {
		return order
	}
	return cmp.Compare(a.index, b.index)
}

func (r *Ranking) Hits() iter.Seq[Hit] { return slices.Values(r.hits) }

func (d Document) Match(hit Hit) (Match, error) {
	position := SourcePosition{PageLine: PageLine{Page: 1, Line: 1}, Column: 1}
	for index, text := range chunks(d.text, d.entry.source.ChunkEnds) {
		if index == hit.index {
			return Match{Document: d.Header(), Chunk: index + 1, Start: position, Text: text, Score: hit.score}, nil
		}
		position.advance(text)
	}
	return Match{}, ErrInvalidIndex
}

func vectorNorm(vector []float32) float64 {
	var sum float64
	for _, value := range vector {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return 0
		}
		sum += float64(value) * float64(value)
	}
	return math.Sqrt(sum)
}
