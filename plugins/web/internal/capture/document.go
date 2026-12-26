package capture

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"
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

// Document is a page as it was read once. Its ID names exactly this content.
type Document struct {
	id         string
	content    Content
	totalRunes int64
}

func NewDocument(content Content) (Document, error) {
	if err := ValidateURL(content.URL); err != nil {
		return Document{}, err
	}
	if !utf8.ValidString(content.Text) || len(content.Text) > MaxDocumentBytes || content.Format == "" || content.Format.Validate() != nil {
		return Document{}, ErrDocument
	}
	return Document{
		id:         identity.DigestStrings(content.URL, string(content.Format), content.Text).String(),
		content:    content,
		totalRunes: int64(utf8.RuneCountInString(content.Text)),
	}, nil
}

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
	if offset < 0 || offset > d.totalRunes || limit < 1 || limit > MaxPageRunes {
		return Page{}, ErrRange
	}
	end := min(d.totalRunes, offset+limit)
	rest := d.content.Text[runeStart(d.content.Text, offset):]
	page := Page{
		SnapshotID: d.id, URL: d.content.URL, Format: d.content.Format,
		Content: rest[:runeStart(rest, end-offset)], Offset: offset, TotalRunes: d.totalRunes,
	}
	if end < d.totalRunes {
		page.NextOffset = new(end)
	}
	return page, nil
}

// runeStart returns where a character begins, counted from 0. The character
// after the last one begins at the end.
func runeStart(text string, character int64) int {
	for position := range text {
		if character == 0 {
			return position
		}
		character--
	}
	return len(text)
}
