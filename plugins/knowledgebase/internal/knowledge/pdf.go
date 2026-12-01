package knowledge

import (
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
)

var ErrPDFProject = errors.New("knowledge base: a PDF material must remain bound to a native PDF in its Project")

type PDFSource struct {
	InstallationID string   `json:"installationId"`
	ID             string   `json:"id"`
	Revision       string   `json:"revision"`
	Render         string   `json:"render"`
	Gaps           []uint16 `json:"gaps,omitzero"`
}

func (p *PDFSource) clone() *PDFSource {
	if p == nil {
		return nil
	}
	value := *p
	value.Gaps = slices.Clone(p.Gaps)
	return &value
}

func (p PDFSource) valid(content Content) bool {
	_, err := identity.ParseInstallation(p.InstallationID)
	return err == nil && content.Project != "" && p.ID != "" && p.Revision != "" && p.Render != "" && strings.HasSuffix(content.Text, string(pageBreak))
}

func SourcePages(text string) []string {
	return strings.Split(strings.TrimSuffix(text, string(pageBreak)), string(pageBreak))
}

func NewPDFDraft(content Content, source PDFSource) (Draft, error) {
	if !source.valid(content) {
		return Draft{}, ErrInvalidDocument
	}
	draft, err := NewDraft(content)
	draft.pdf = source.clone()
	return draft, err
}

func (d Document) PreparePDFCorrection(project string, expected int64, page int, text string) (Draft, error) {
	if d.draft.pdf == nil || d.draft.content.Project != project {
		return Draft{}, ErrNotFound
	}
	if err := d.CheckReplacement(expected, d.draft.content.ID); err != nil {
		return Draft{}, err
	}
	content := d.draft.content
	pages := SourcePages(content.Text)
	if page < 1 || page > len(pages) || strings.ContainsRune(text, pageBreak) {
		return Draft{}, ErrInvalidDocument
	}
	pages[page-1] = text
	content.Text = strings.Join(pages, string(pageBreak)) + string(pageBreak)
	return NewPDFDraft(content, *d.draft.pdf)
}
