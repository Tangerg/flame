package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/plugins/knowledgebase/contracts/researchartifact"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
)

var errHumanPDF = errors.New("knowledge base: a person must import or correct PDF material")
var errPDFTruncated = errors.New("knowledge base: the selected render has truncated text")

func (l *library) importPDF(ctx context.Context, command pluginmcp.Command[wire.ImportPDFInput]) (knowledge.Header, error) {
	original, err := command.RequestInput()
	if err != nil {
		return knowledge.Header{}, err
	}
	return l.indexDocument(ctx, wire.ImportPDF, string(command.ID), original, func(ctx context.Context) (knowledge.Draft, int64, error) {
		input := command.Input
		if err := requireHumanPDF(ctx); err != nil {
			return knowledge.Draft{}, 0, err
		}
		if err := checkClaimProject(input.Project); err != nil {
			return knowledge.Draft{}, 0, knowledge.ErrInvalidDocument
		}
		contract, methods, err := researchartifact.Contract()
		if err != nil {
			return knowledge.Draft{}, 0, err
		}
		result, err := callArtifact(ctx, l, input.Source.InstallationID, contract, methods.ExtractPDF, researchartifact.PDFRequest{
			Project: input.Project, ID: input.Source.ID, Revision: input.Source.Revision, Render: input.Source.Render,
		})
		if err != nil {
			return knowledge.Draft{}, 0, err
		}
		if !result.Available {
			return knowledge.Draft{}, 0, knowledge.ErrNotFound
		}
		if result.Truncated {
			return knowledge.Draft{}, 0, errPDFTruncated
		}
		if len(knowledge.SourcePages(result.Text)) != int(result.Pages) {
			return knowledge.Draft{}, 0, knowledge.ErrInvalidDocument
		}
		draft, err := knowledge.NewPDFDraft(knowledge.Content{
			ID: input.ID, Project: input.Project, Title: result.Title, Source: result.Title, Text: result.Text,
		}, knowledge.PDFSource{
			InstallationID: input.Source.InstallationID, ID: input.Source.ID, Revision: input.Source.Revision, Render: input.Source.Render, Gaps: result.Gaps,
		})
		return draft, input.ExpectedRevision, err
	})
}

func (l *library) correctPDF(ctx context.Context, command pluginmcp.Command[wire.CorrectPDFInput]) (knowledge.Header, error) {
	original, err := command.RequestInput()
	if err != nil {
		return knowledge.Header{}, err
	}
	return l.indexDocument(ctx, wire.CorrectPDF, string(command.ID), original, func(ctx context.Context) (knowledge.Draft, int64, error) {
		input := command.Input
		if err := requireHumanPDF(ctx); err != nil {
			return knowledge.Draft{}, 0, err
		}
		current, err := l.store.read(ctx, input.ID)
		if err != nil {
			return knowledge.Draft{}, 0, err
		}
		draft, err := current.PreparePDFCorrection(input.Project, input.ExpectedRevision, input.Page, input.Text)
		return draft, input.ExpectedRevision, err
	})
}

func requireHumanPDF(ctx context.Context) error {
	invocation, err := pluginmcp.InvocationFromContext(ctx)
	if err != nil {
		return err
	}
	if invocation.Origin != extension.Human {
		return errHumanPDF
	}
	return nil
}
