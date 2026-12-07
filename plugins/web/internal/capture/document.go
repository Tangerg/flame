package capture

import (
	"crypto/sha256"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/Tangerg/scope/httpguard"
	"github.com/Tangerg/scope/tools/web"
)

const (
	MaxDocumentBytes = 2 << 20
	MaxPageRunes     = 8192
	MaxDocuments     = 32
	MaxArchiveBytes  = 64 << 20
)

var (
	ErrDocument = errors.New("web: invalid document snapshot")
	ErrRange    = errors.New("web: invalid snapshot page range")
	ErrNotFound = errors.New("web: snapshot is absent or has been evicted")
)

type Content struct {
	URL    string            `json:"url"`
	Format web.ContentFormat `json:"format"`
	Text   string            `json:"text"`
}

type Page struct {
	SnapshotID string            `json:"snapshotId"`
	URL        string            `json:"url"`
	Format     web.ContentFormat `json:"format"`
	Content    string            `json:"content"`
	Offset     int64             `json:"offset"`
	TotalRunes int64             `json:"totalRunes"`
	NextOffset *int64            `json:"nextOffset,omitzero"`
}

type Document struct {
	id         string
	content    Content
	totalRunes int64
	pageStarts []int
}

func indexDocument(id string, content Content) Document {
	d := Document{id: id, content: content}
	for pos := range content.Text {
		if d.totalRunes%MaxPageRunes == 0 {
			d.pageStarts = append(d.pageStarts, pos)
		}
		d.totalRunes++
	}
	return d
}

func (c Content) validate() error {
	if err := ValidateURL(c.URL); err != nil {
		return err
	}
	if !utf8.ValidString(c.Text) || len(c.Text) > MaxDocumentBytes || c.Format == "" || c.Format.Validate() != nil {
		return ErrDocument
	}
	return nil
}

func Encode(content Content) (Document, []byte, error) {
	if err := content.validate(); err != nil {
		return Document{}, nil, err
	}
	encoded, err := json.Marshal(content, json.Deterministic(true))
	if err != nil {
		return Document{}, nil, err
	}
	return indexDocument(documentID(encoded), content), encoded, nil
}

// Reader retains one immutable decode. Every read still verifies the bytes
// returned by the archive, including after eviction or an external write.
type Reader struct {
	last atomic.Pointer[Document]
}

func (r *Reader) Open(id string, encoded []byte) (Document, error) {
	if documentID(encoded) != id {
		return Document{}, ErrDocument
	}
	if last := r.last.Load(); last != nil && last.id == id {
		return *last, nil
	}
	var content Content
	if err := json.Unmarshal(encoded, &content, json.RejectUnknownMembers(true)); err != nil {
		return Document{}, err
	}
	if err := content.validate(); err != nil {
		return Document{}, err
	}
	document := indexDocument(id, content)
	r.last.Store(&document)
	return document, nil
}

func documentID(encoded []byte) string { return fmt.Sprintf("%x", sha256.Sum256(encoded)) }

const MaxURLBytes = 4096

func ValidateURL(raw string) error {
	if !utf8.ValidString(raw) || len(raw) > MaxURLBytes || strings.TrimSpace(raw) != raw {
		return ErrDocument
	}
	if _, err := httpguard.ParseEndpoint(raw); err != nil {
		return ErrDocument
	}
	return nil
}

func (d Document) ID() string { return d.id }

func (d Document) Page(offset, limit int64) (Page, error) {
	if d.id == "" {
		return Page{}, ErrDocument
	}
	if offset < 0 || offset > d.totalRunes || limit < 1 || limit > MaxPageRunes {
		return Page{}, ErrRange
	}
	end := min(d.totalRunes, offset+limit)
	page := Page{
		SnapshotID: d.id, URL: d.content.URL, Format: d.content.Format,
		Content: d.content.Text[d.byteOffset(offset):d.byteOffset(end)], Offset: offset, TotalRunes: d.totalRunes,
	}
	if end < d.totalRunes {
		page.NextOffset = new(end)
	}
	return page, nil
}

func (d Document) byteOffset(at int64) int {
	if at == d.totalRunes {
		return len(d.content.Text)
	}
	pos := d.pageStarts[at/MaxPageRunes]
	for range at % MaxPageRunes {
		_, width := utf8.DecodeRuneInString(d.content.Text[pos:])
		pos += width
	}
	return pos
}
