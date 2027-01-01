package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/plugin/researchartifact"
	frame "github.com/Tangerg/frame/sdk/go"
)

var errPDFTruncated = errors.New("knowledge base: the selected render has truncated text")

func (l *library) importPDF(ctx context.Context, invocation frame.Invocation, input wire.ImportPDFInput) (knowledge.Header, error) {
	return l.indexDocument(ctx, invocation, input.ExpectedRevision, func(ctx context.Context) (knowledge.Draft, error) {
		if err := requireHuman(ctx); err != nil {
			return knowledge.Draft{}, err
		}
		if err := requireProject(input.Project); err != nil {
			return knowledge.Draft{}, err
		}
		provider := l.artifacts.provider(input.Source.InstallationID)
		if !provider.Valid() {
			return knowledge.Draft{}, knowledge.ErrNotFound
		}
		result, err := l.artifacts.methods.ExtractPDF.Query(ctx, provider, researchartifact.PDFRequest{
			Project: input.Project, ID: input.Source.ID, Revision: input.Source.Revision, Render: input.Source.Render,
		})
		if err != nil {
			return knowledge.Draft{}, err
		}
		if !result.Available {
			return knowledge.Draft{}, knowledge.ErrNotFound
		}
		if result.Truncated {
			return knowledge.Draft{}, errPDFTruncated
		}
		if len(knowledge.SourcePages(result.Text)) != int(result.Pages) {
			return knowledge.Draft{}, knowledge.ErrInvalidDocument
		}
		return knowledge.NewPDFDraft(knowledge.Content{
			Metadata: knowledge.Metadata{ID: input.ID, Project: input.Project, Title: result.Title, Source: result.Title},
			Text:     result.Text,
		}, knowledge.PDFSource{
			InstallationID: input.Source.InstallationID, ID: input.Source.ID, Revision: input.Source.Revision, Render: input.Source.Render, Gaps: result.Gaps,
		}, input.FirstPageText)
	})
}

func (l *library) correctPDF(ctx context.Context, invocation frame.Invocation, input wire.CorrectPDFInput) (knowledge.Header, error) {
	return l.indexDocument(ctx, invocation, input.ExpectedRevision, func(ctx context.Context) (knowledge.Draft, error) {
		if err := requireHuman(ctx); err != nil {
			return knowledge.Draft{}, err
		}
		current, err := l.store.read(ctx, input.ID)
		if err != nil {
			return knowledge.Draft{}, err
		}
		return current.PreparePDFCorrection(input.Project, input.ExpectedRevision, input.Page, input.Text)
	})
}
