package knowledge

import (
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"
)

var (
	ErrPDFProject      = errors.New("knowledge base: a PDF material must remain bound to a native PDF in its project")
	ErrPDFTextRequired = errors.New("knowledge base: enter text for the first page of this PDF")
)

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

func (p PDFSource) valid(project string) bool {
	_, err := identity.ParseInstallation(p.InstallationID)
	return err == nil && project != "" && p.ID != "" && p.Revision != "" && p.Render != ""
}

func SourcePages(text string) []string {
	return strings.Split(strings.TrimSuffix(text, string(pageBreak)), string(pageBreak))
}

func NewPDFDraft(content Content, source PDFSource, firstPageText string) (Draft, error) {
	if !source.valid(content.Project) || !strings.HasSuffix(content.Text, string(pageBreak)) {
		return Draft{}, ErrInvalidDocument
	}
	if strings.TrimSpace(firstPageText) != "" {
		var err error
		content, err = content.withPDFPage(1, firstPageText)
		if err != nil {
			return Draft{}, err
		}
	}
	if strings.TrimSpace(content.Text) == "" {
		return Draft{}, ErrPDFTextRequired
	}
	return newPDFDraft(content, &source)
}

func newPDFDraft(content Content, source *PDFSource) (Draft, error) {
	draft, err := NewDraft(content)
	if err != nil {
		return Draft{}, err
	}
	draft.pdf = source.clone()
	return draft, nil
}

func (c Content) withPDFPage(page int, text string) (Content, error) {
	pages := SourcePages(c.Text)
	if page < 1 || page > len(pages) || strings.ContainsRune(text, pageBreak) {
		return Content{}, ErrInvalidDocument
	}
	pages[page-1] = text
	c.Text = strings.Join(pages, string(pageBreak)) + string(pageBreak)
	return c, nil
}

func (d Document) PreparePDFCorrection(project string, expected int64, page int, text string) (Draft, error) {
	if d.entry.source.PDF == nil || d.entry.source.Project != project {
		return Draft{}, ErrNotFound
	}
	if err := d.entry.checkNextRevision(expected); err != nil {
		return Draft{}, err
	}
	content, err := d.Content().withPDFPage(page, text)
	if err != nil {
		return Draft{}, err
	}
	return newPDFDraft(content, d.entry.source.PDF)
}
