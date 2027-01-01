package knowledge

import (
	"errors"
	"iter"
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

// Metadata.Project is the only Project whose Runs may retrieve the document.
// An empty Project shares it with every Run.
type Metadata struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Source  string `json:"source"`
	Project string `json:"project,omitzero"`
}

type Content struct {
	Metadata
	Text string `json:"text" jsonschema:"minLength=1"`
}

func (Content) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"id":     {MinLength: new(uint64(1)), MaxLength: new(uint64(MaxIDRunes))},
		"title":  {MinLength: new(uint64(1)), MaxLength: new(uint64(maxTitleRunes))},
		"source": {MinLength: new(uint64(1)), MaxLength: new(uint64(maxSourceRunes))},
		"text":   {MaxLength: new(uint64(maxContentRunes))},
	}}
}

type Header struct {
	Metadata
	Revision int64      `json:"revision"`
	Chunks   int        `json:"chunks"`
	Space    string     `json:"space"`
	PDF      *PDFSource `json:"pdf,omitzero"`
}

type Summary struct {
	Header
	MissingPDFPages []int `json:"missingPdfPages,omitzero"`
}

// EntrySnapshot keeps the locations and gaps of one revision. Listing a
// Project needs neither the original text nor the vectors.
type EntrySnapshot struct {
	Metadata
	Revision        int64      `json:"revision"`
	Space           string     `json:"space"`
	ChunkEnds       []int      `json:"chunkEnds"`
	PDF             *PDFSource `json:"pdf,omitzero"`
	MissingPDFPages []int      `json:"missingPdfPages,omitzero"`
}

type Draft struct {
	content   Content
	chunkEnds []int
	pdf       *PDFSource
}

func NewDraft(content Content) (Draft, error) {
	if err := content.Metadata.validate(); err != nil {
		return Draft{}, err
	}
	if !validText(content.Text, maxContentRunes) {
		return Draft{}, ErrInvalidDocument
	}
	return Draft{content: content, chunkEnds: packBlocks([]rune(content.Text))}, nil
}

func validText(value string, limit int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= limit
}

func (m Metadata) validate() error {
	if !validText(m.ID, MaxIDRunes) || !validText(m.Title, maxTitleRunes) || !validText(m.Source, maxSourceRunes) {
		return ErrInvalidDocument
	}
	if _, err := identity.ParseOptionalProject(m.Project); err != nil {
		return ErrInvalidDocument.Wrap(err)
	}
	return nil
}

func (d Draft) Texts() []string {
	texts := make([]string, 0, len(d.chunkEnds))
	for _, text := range chunks(d.content.Text, d.chunkEnds) {
		texts = append(texts, text)
	}
	return texts
}

// Chunk ends count Unicode code points. Slice the original text at their UTF-8 boundaries.
func chunks(text string, ends []int) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		offset, position := 0, 0
		for index, end := range ends {
			start := offset
			for position < end {
				_, width := utf8.DecodeRuneInString(text[offset:])
				offset += width
				position++
			}
			if !yield(index, text[start:offset]) {
				return
			}
		}
	}
}

func (d Draft) Content() Content { return d.content }

// IndexedDraft holds one vector per chunk, one after another.
type IndexedDraft struct {
	draft   Draft
	space   string
	vectors []float32
}

func (d IndexedDraft) ID() string { return d.draft.content.ID }

func (d IndexedDraft) Text() string { return d.draft.content.Text }

func (d IndexedDraft) Vectors() []float32 { return slices.Clone(d.vectors) }

func (d Draft) Index(space string, vectors [][]float32) (IndexedDraft, error) {
	if space == "" || len(vectors) == 0 || len(vectors) != len(d.chunkEnds) {
		return IndexedDraft{}, ErrInvalidIndex
	}
	for _, vector := range vectors {
		if len(vector) != len(vectors[0]) || vectorNorm(vector) == 0 {
			return IndexedDraft{}, ErrInvalidIndex
		}
	}
	return IndexedDraft{draft: d, space: space, vectors: slices.Concat(vectors...)}, nil
}

// An Entry owns the revision and visibility of a document. Only operations
// on its text need to load a full Document.
type Entry struct{ source EntrySnapshot }

// RestoreEntry takes ownership of the decoded snapshot.
func RestoreEntry(s EntrySnapshot) (Entry, error) {
	if err := s.Metadata.validate(); err != nil {
		return Entry{}, err
	}
	if s.Revision <= 0 || s.Revision > exactint.Maximum {
		return Entry{}, ErrInvalidDocument
	}
	if s.Space == "" || len(s.ChunkEnds) == 0 || len(s.ChunkEnds) > MaxChunks {
		return Entry{}, ErrInvalidIndex
	}
	start := 0
	for _, end := range s.ChunkEnds {
		if end <= start || end > maxContentRunes || end-start > chunkRunes {
			return Entry{}, ErrInvalidIndex
		}
		start = end
	}
	if s.PDF != nil && !s.PDF.valid(s.Project) {
		return Entry{}, ErrInvalidDocument
	}
	return Entry{source: s}, nil
}

func (d Entry) Exists() bool { return d.source.Revision != 0 }

func (d Entry) Header() Header {
	s := d.source
	return Header{Metadata: s.Metadata, Revision: s.Revision, Chunks: len(s.ChunkEnds), Space: s.Space, PDF: s.PDF.clone()}
}

func (d Entry) Summary() Summary {
	return Summary{Header: d.Header(), MissingPDFPages: slices.Clone(d.source.MissingPDFPages)}
}

func (d Entry) Snapshot() EntrySnapshot {
	s := d.source
	s.PDF = s.PDF.clone()
	s.ChunkEnds = slices.Clone(s.ChunkEnds)
	s.MissingPDFPages = slices.Clone(s.MissingPDFPages)
	return s
}

func (d Entry) Replace(expected int64, indexed IndexedDraft) (Entry, error) {
	if len(indexed.draft.chunkEnds) == 0 {
		return Entry{}, ErrInvalidDocument
	}
	if err := d.CheckDraftReplacement(expected, indexed.draft); err != nil {
		return Entry{}, err
	}
	draft := indexed.draft
	next := EntrySnapshot{
		Metadata: draft.content.Metadata, Revision: d.source.Revision + 1, Space: indexed.space,
		ChunkEnds: draft.chunkEnds, PDF: draft.pdf,
	}
	if next.PDF != nil {
		for index, page := range SourcePages(draft.content.Text) {
			if strings.TrimSpace(page) == "" {
				next.MissingPDFPages = append(next.MissingPDFPages, index+1)
			}
		}
	}
	return Entry{source: next}, nil
}

func (d Entry) Move(expected int64, from, to string) (Entry, error) {
	if !d.Exists() || d.source.Project != from || from == "" {
		return Entry{}, ErrNotFound
	}
	if err := d.checkNextRevision(expected); err != nil {
		return Entry{}, err
	}
	if d.source.PDF != nil {
		return Entry{}, ErrPDFProject
	}
	if _, err := identity.ParseProject(to); err != nil || from == to {
		return Entry{}, ErrInvalidDocument
	}
	d.source.Project = to
	d.source.Revision++
	return d, nil
}

func (d Entry) CheckDraftReplacement(expected int64, draft Draft) error {
	if err := d.checkNextRevision(expected); err != nil {
		return err
	}
	if !d.Exists() {
		return nil
	}
	if draft.content.ID != d.source.ID {
		return ErrInvalidDocument
	}
	if draft.content.Project != d.source.Project {
		return ErrNotFound
	}
	if d.source.PDF != nil && draft.pdf == nil {
		return ErrPDFProject
	}
	return nil
}

func (d Entry) checkNextRevision(expected int64) error {
	if expected != d.source.Revision {
		return ErrRevisionConflict
	}
	// Advancing retains the current source alongside every earlier revision.
	if d.source.Revision > maxRetainedSourceRevisions {
		return ErrCapacity
	}
	return nil
}

func (d Entry) CheckDeletion(expected int64) error {
	if !d.Exists() {
		return ErrNotFound
	}
	if expected != d.source.Revision {
		return ErrRevisionConflict
	}
	return nil
}

type Document struct {
	entry Entry
	text  string
}

// Vectors describe these exact ranges. Re-running the current chunker
// could silently attach retained vectors to different text.
func (d Entry) WithText(text string) (Document, error) {
	if !utf8.ValidString(text) || strings.TrimSpace(text) == "" || d.source.PDF != nil && !strings.HasSuffix(text, string(pageBreak)) {
		return Document{}, ErrInvalidDocument
	}
	ends := d.source.ChunkEnds
	if ends[len(ends)-1] != utf8.RuneCountInString(text) {
		return Document{}, ErrInvalidIndex
	}
	return Document{entry: d, text: text}, nil
}

func (d Document) Revision() int64 { return d.entry.source.Revision }

func (d Document) Header() Header { return d.entry.Header() }

func (d Document) Content() Content { return Content{Metadata: d.entry.source.Metadata, Text: d.text} }

func (d Document) PrepareReindex(expected int64) (Draft, error) {
	if !d.entry.Exists() {
		return Draft{}, ErrNotFound
	}
	if err := d.entry.checkNextRevision(expected); err != nil {
		return Draft{}, err
	}
	draft, err := NewDraft(d.Content())
	draft.pdf = d.entry.source.PDF
	return draft, err
}
