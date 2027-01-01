package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/go-sdk/jsonrpc"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func (p *Pool) Resources(ctx context.Context, server mcpserver.Server, cursor string) (page mcpapp.ResourcePage, err error) {
	ctx, cancel := answering(ctx, server)
	defer cancel()
	err = p.read(ctx, server, func(ctx context.Context, session *sdk.ClientSession) (err error) {
		page, err = resourcePage(ctx, session, cursor)
		return err
	})
	return page, err
}

func resourcePage(ctx context.Context, session *sdk.ClientSession, cursor string) (page mcpapp.ResourcePage, err error) {
	if offer := session.InitializeResult(); offer == nil || offer.Capabilities == nil || offer.Capabilities.Resources == nil {
		return page, nil
	}
	listed, err := session.ListResources(ctx, &sdk.ListResourcesParams{Cursor: cursor})
	if err != nil {
		return page, err
	}
	for _, resource := range listed.Resources {
		page.Resources = append(page.Resources, mcpapp.Resource{
			URI: resource.URI, Name: resource.Name, Title: resource.Title, Description: resource.Description,
			MediaType: resource.MIMEType, Size: int64(resource.Size),
		})
	}
	page.Next = listed.NextCursor
	if page.Next != "" {
		return page, nil
	}
	for template, err := range session.ResourceTemplates(ctx, nil) {
		if answer, ok := errors.AsType[*jsonrpc.Error](err); ok && answer.Code == jsonrpc.CodeMethodNotFound {
			break
		}
		if err != nil {
			return page, err
		}
		page.Resources = append(page.Resources, mcpapp.Resource{
			URITemplate: template.URITemplate, Name: template.Name, Title: template.Title, Description: template.Description,
			MediaType: template.MIMEType,
		})
	}
	return page, nil
}

func (p *Pool) ReadResource(ctx context.Context, server mcpserver.Server, uri string) ([]mcpapp.ResourceContent, error) {
	var result *sdk.ReadResourceResult
	err := p.read(ctx, server, func(ctx context.Context, session *sdk.ClientSession) (err error) {
		result, err = session.ReadResource(ctx, &sdk.ReadResourceParams{URI: uri})
		return err
	})
	if err != nil {
		return nil, err
	}
	if result.NeedsInput() {
		return nil, &mcpserver.RequestError{Server: server.Name, Reason: "asks for input first, which only a tool call can give", Refused: true}
	}
	contents := make([]mcpapp.ResourceContent, 0, len(result.Contents))
	for _, part := range result.Contents {
		contents = append(contents, mcpapp.ResourceContent{URI: part.URI, MediaType: part.MIMEType, Text: part.Text, Data: part.Blob})
	}
	return contents, nil
}

func (p *Pool) read(ctx context.Context, server mcpserver.Server, request func(context.Context, *sdk.ClientSession) error) error {
	release, err := p.admit(server.Name, false)
	if err != nil {
		return err
	}
	defer release()
	session, err := p.inner.beginReading(server)
	if err != nil {
		return err
	}
	defer p.inner.endReading(session)
	if err := request(ctx, session); err != nil {
		return failedReading(ctx, server.Name, err)
	}
	return nil
}

func failedReading(ctx context.Context, server mcpserver.Name, err error) error {
	if canceled := frame.ContextError(ctx); canceled != nil && !errors.Is(canceled, errNoAnswer) {
		return canceled
	}
	ended := errors.Is(err, sdk.ErrConnectionClosed)
	if answer, ok := errors.AsType[*jsonrpc.Error](err); ok && !ended {
		return &mcpserver.RequestError{Server: server, Reason: "answered: " + answer.Message, Refused: true}
	}
	slog.WarnContext(ctx, "mcp: a request for resources failed", telemetry.MCPServer(server.String()), telemetry.Error(err))
	if ended {
		return &mcpserver.NotConnectedError{Server: server}
	}
	failed := &mcpserver.RequestError{Server: server, Reason: "gave no usable answer", Cause: err}
	if errors.Is(err, errNoAnswer) {
		failed.Reason = "took too long to answer"
	} else if status, ok := errors.AsType[*sdk.HTTPError](err); ok {
		failed.Reason = fmt.Sprintf("answered with HTTP status %d", status.StatusCode)
	}
	return failed
}

func (c *connections) beginReading(server mcpserver.Server) (*sdk.ClientSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.findLocked(server.Name)
	if c.closed || current == nil || current.session == nil || !current.config.SameConnection(server) {
		return nil, &mcpserver.NotConnectedError{Server: server.Name}
	}
	c.readings[current.session]++
	return current.session, nil
}

func (c *connections) endReading(session *sdk.ClientSession) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readings[session]--
	if c.readings[session] == 0 {
		delete(c.readings, session)
	}
}
