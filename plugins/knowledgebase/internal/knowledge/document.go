package knowledge

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/jsonschema"
)

const (
	MaxDocuments               = 32
	maxRetainedSourceRevisions = 32
	maxContentRunes            = 128 * 1024
	MaxIDRunes                 = 128
	maxTitleRunes              = 256
	maxSourceRunes             = 2048
	MaxQueryRunes              = 4096
	chunkRunes                 = 1024
	// Adjacent packed chunks always cover more than one full chunk unless the
	// final chunk is short. Whole paragraphs and fences can therefore require
	// at most twice the fixed-width count.
	MaxChunks  = 2 * ((maxContentRunes + chunkRunes - 1) / chunkRunes)
	MaxResults = 8
)

var (
	ErrInvalidDocument  = errkind.New("knowledge base: invalid document")
	ErrRevisionConflict = errors.New("knowledge base: document revision changed")
	ErrCapacity         = errors.New("knowledge base: document capacity reached")
	ErrNotFound         = errors.New("knowledge base: document not found")
	ErrRetired          = errors.New("knowledge base: document identity is retired; import under a new identity")
	ErrInvalidIndex     = errors.New("knowledge base: invalid embedding index")
	ErrEmbeddingSpace   = errors.New("knowledge base: embedding space changed; reindex the documents")
)

// Project names the one Project whose Runs may retrieve the document; empty
// shares it with every Run.
type Content struct {
	ID      string `json:"id" jsonschema:"minLength=1"`
	Title   string `json:"title" jsonschema:"minLength=1"`
	Source  string `json:"source" jsonschema:"minLength=1"`
	Text    string `json:"text" jsonschema:"minLength=1"`
	Project string `json:"project,omitzero"`
}

func (Content) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"id":     {MaxLength: new(uint64(MaxIDRunes))},
		"title":  {MaxLength: new(uint64(maxTitleRunes))},
		"source": {MaxLength: new(uint64(maxSourceRunes))},
		"text":   {MaxLength: new(uint64(maxContentRunes))},
	}}
}

type Header struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Source   string     `json:"source"`
	Project  string     `json:"project,omitzero"`
	Revision int64      `json:"revision"`
	Chunks   int        `json:"chunks"`
	Space    string     `json:"space"`
	PDF      *PDFSource `json:"pdf,omitzero"`
}

type Summary struct {
	Header
	MissingPDFPages []int `json:"missingPdfPages,omitzero"`
}

type SourceSnapshot struct {
	Content   Content    `json:"content"`
	Revision  int64      `json:"revision"`
	Space     string     `json:"space"`
	ChunkEnds []int      `json:"chunkEnds"`
	PDF       *PDFSource `json:"pdf,omitzero"`
}

type Draft struct {
	content   Content
	chunkEnds []int
	pdf       *PDFSource
}

func NewDraft(content Content) (Draft, error) {
	if err := validateContent(content); err != nil {
		return Draft{}, err
	}
	return Draft{content: content, chunkEnds: packBlocks([]rune(content.Text))}, nil
}

func validateContent(content Content) error {
	for _, field := range []struct {
		value   string
		maximum int
	}{
		{content.ID, MaxIDRunes}, {content.Title, maxTitleRunes}, {content.Source, maxSourceRunes}, {content.Text, maxContentRunes},
	} {
		if !utf8.ValidString(field.value) || strings.TrimSpace(field.value) == "" || utf8.RuneCountInString(field.value) > field.maximum {
			return ErrInvalidDocument
		}
	}
	if _, err := identity.ParseOptionalProject(content.Project); err != nil {
		return ErrInvalidDocument.Wrap(err)
	}
	return nil
}

func (d Draft) Texts() []string {
	text := []rune(d.content.Text)
	chunks := make([]string, 0, len(d.chunkEnds))
	start := 0
	for _, end := range d.chunkEnds {
		chunks = append(chunks, string(text[start:end]))
		start = end
	}
	return chunks
}

func (d Draft) Content() Content { return d.content }

type IndexedDraft struct {
	draft   Draft
	space   string
	vectors [][]float32
}

func (d IndexedDraft) ID() string { return d.draft.content.ID }

func (d Draft) Index(space string, vectors [][]float32) (IndexedDraft, error) {
	if space == "" || !validVectors(vectors, len(d.chunkEnds)) {
		return IndexedDraft{}, ErrInvalidIndex
	}
	return IndexedDraft{draft: d, space: space, vectors: cloneVectors(vectors)}, nil
}

func validVectors(vectors [][]float32, chunks int) bool {
	if len(vectors) == 0 || len(vectors) != chunks {
		return false
	}
	for _, vector := range vectors {
		if len(vector) != len(vectors[0]) || vectorNorm(vector) == 0 {
			return false
		}
	}
	return true
}

type Document struct {
	draft    Draft
	revision int64
	space    string
}

func RestoreSource(snapshot SourceSnapshot) (Document, error) {
	if err := validateContent(snapshot.Content); err != nil {
		return Document{}, err
	}
	// Vectors describe these exact source ranges. Re-running the latest
	// chunker here could silently attach retained vectors to different text.
	if snapshot.Space == "" || len(snapshot.ChunkEnds) == 0 || len(snapshot.ChunkEnds) > MaxChunks {
		return Document{}, ErrInvalidIndex
	}
	length, start := utf8.RuneCountInString(snapshot.Content.Text), 0
	for _, end := range snapshot.ChunkEnds {
		if end <= start || end > length || end-start > chunkRunes {
			return Document{}, ErrInvalidIndex
		}
		start = end
	}
	if start != length {
		return Document{}, ErrInvalidIndex
	}
	if snapshot.PDF != nil && !snapshot.PDF.valid(snapshot.Content) {
		return Document{}, ErrInvalidDocument
	}
	draft := Draft{content: snapshot.Content, chunkEnds: slices.Clone(snapshot.ChunkEnds), pdf: snapshot.PDF.clone()}
	if snapshot.Revision <= 0 || snapshot.Revision > exactint.Maximum {
		return Document{}, ErrInvalidDocument
	}
	return Document{draft: draft, revision: snapshot.Revision, space: snapshot.Space}, nil
}

func (d Document) Replace(expected int64, indexed IndexedDraft) (Document, error) {
	if len(indexed.draft.chunkEnds) == 0 {
		return Document{}, ErrInvalidDocument
	}
	if err := d.CheckDraftReplacement(expected, indexed.draft); err != nil {
		return Document{}, err
	}
	return Document{draft: indexed.draft, revision: d.revision + 1, space: indexed.space}, nil
}

func (d IndexedDraft) Vectors() [][]float32 { return cloneVectors(d.vectors) }

func (d Document) Move(expected int64, from, to string) (Document, error) {
	if !d.Exists() || d.draft.content.Project != from || from == "" {
		return Document{}, ErrNotFound
	}
	if err := d.checkNextRevision(expected); err != nil {
		return Document{}, err
	}
	if d.draft.pdf != nil {
		return Document{}, ErrPDFProject
	}
	if _, err := identity.ParseProject(to); err != nil || from == to {
		return Document{}, ErrInvalidDocument
	}
	d.draft.content.Project = to
	d.revision++
	return d, nil
}

func (d Document) CheckDraftReplacement(expected int64, draft Draft) error {
	if err := d.checkNextRevision(expected); err != nil {
		return err
	}
	if !d.Exists() {
		return nil
	}
	if draft.content.ID != d.draft.content.ID {
		return ErrInvalidDocument
	}
	if draft.content.Project != d.draft.content.Project {
		return ErrNotFound
	}
	if d.draft.pdf != nil && draft.pdf == nil {
		return ErrPDFProject
	}
	return nil
}

func (d Document) checkNextRevision(expected int64) error {
	if expected != d.revision {
		return ErrRevisionConflict
	}
	// Advancing retains the current source alongside every earlier revision.
	if d.revision > maxRetainedSourceRevisions {
		return ErrCapacity
	}
	return nil
}

func (d Document) CheckDeletion(expected int64) error {
	if !d.Exists() {
		return ErrNotFound
	}
	if expected != d.revision {
		return ErrRevisionConflict
	}
	return nil
}

func (d Document) PrepareReindex(expected int64) (Draft, error) {
	if !d.Exists() {
		return Draft{}, ErrNotFound
	}
	if err := d.checkNextRevision(expected); err != nil {
		return Draft{}, err
	}
	draft, err := NewDraft(d.draft.content)
	draft.pdf = d.draft.pdf
	return draft, err
}

func (d Document) Content() Content { return d.draft.content }

func (d Document) Exists() bool { return d.revision != 0 }

func (d Document) Header() Header {
	content := d.draft.content
	return Header{
		ID: content.ID, Title: content.Title, Source: content.Source, Project: content.Project,
		Revision: d.revision, Chunks: len(d.draft.chunkEnds), Space: d.space, PDF: d.draft.pdf.clone(),
	}
}

func (d Document) Summary() Summary {
	summary := Summary{Header: d.Header()}
	if d.draft.pdf == nil {
		return summary
	}
	for index, page := range SourcePages(d.draft.content.Text) {
		if strings.TrimSpace(page) == "" {
			summary.MissingPDFPages = append(summary.MissingPDFPages, index+1)
		}
	}
	return summary
}

func (d Document) SourceSnapshot() SourceSnapshot {
	return SourceSnapshot{Content: d.draft.content, Revision: d.revision, Space: d.space, ChunkEnds: slices.Clone(d.draft.chunkEnds), PDF: d.draft.pdf.clone()}
}

type Match struct {
	Document Header         `json:"document"`
	Chunk    int            `json:"chunk"`
	Start    SourcePosition `json:"start"`
	Text     string         `json:"text"`
	Score    float64        `json:"score"`
}

type IndexedDocument struct {
	document Document
	vectors  [][]float32
}

// WithVectors takes ownership of vectors decoded for this exact revision.
func (d Document) WithVectors(vectors [][]float32) (IndexedDocument, error) {
	if !validVectors(vectors, len(d.draft.chunkEnds)) {
		return IndexedDocument{}, ErrInvalidIndex
	}
	return IndexedDocument{document: d, vectors: vectors}, nil
}

func (d IndexedDocument) Search(space string, query []float32) ([]Match, error) {
	if space != d.document.space {
		return nil, ErrEmbeddingSpace
	}
	queryNorm := vectorNorm(query)
	if queryNorm == 0 || len(d.vectors) == 0 || len(query) != len(d.vectors[0]) {
		return nil, ErrInvalidIndex
	}
	texts := d.document.draft.Texts()
	matches := make([]Match, 0, len(texts))
	header := d.document.Header()
	position := SourcePosition{PageLine: PageLine{Page: 1, Line: 1}, Column: 1}
	for i, vector := range d.vectors {
		var dot float64
		for j, value := range vector {
			dot += float64(value) * float64(query[j])
		}
		score := dot / (queryNorm * vectorNorm(vector))
		text := texts[i]
		if score > 0 {
			matches = append(matches, Match{Document: header, Chunk: i + 1, Start: position, Text: text, Score: min(1, score)})
		}
		position.advance(text)
	}
	return matches, nil
}

func Rank(matches []Match, limit int) []Match {
	slices.SortFunc(matches, func(a, b Match) int {
		if order := cmp.Compare(b.Score, a.Score); order != 0 {
			return order
		}
		if order := cmp.Compare(a.Document.ID, b.Document.ID); order != 0 {
			return order
		}
		return cmp.Compare(a.Chunk, b.Chunk)
	})
	return matches[:min(limit, len(matches))]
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

func cloneVectors(vectors [][]float32) [][]float32 {
	result := make([][]float32, len(vectors))
	for i, vector := range vectors {
		result[i] = slices.Clone(vector)
	}
	return result
}
