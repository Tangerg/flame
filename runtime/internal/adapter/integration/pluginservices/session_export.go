package pluginservices

import (
	"bytes"
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

var errRenderUnconfirmed = errors.New("session markdown: rendered document does not match its reported identity")

func (c *CommandCalls) RenderSessionMarkdown(ctx context.Context, sessionID identity.SessionID, document []byte) (_ string, returned error) {
	contract, err := pluginsdk.SessionMarkdownContract()
	if err != nil {
		return "", err
	}
	render, err := pluginsdk.RenderSessionMarkdownMethod()
	if err != nil {
		return "", err
	}
	read, err := pluginsdk.ReadDocumentRangeMethod()
	if err != nil {
		return "", err
	}
	identified := pluginsdk.IdentifyDocument(document)
	if err := identified.Validate(); err != nil {
		return "", err
	}
	location, borrowed, err := contributionSession(ctx, c.framework, c.installations, c.selections, c.backends, contract)
	if err != nil {
		return "", err
	}
	defer func() { returned = errors.Join(returned, borrowed.Close()) }()
	invocation, err := operation.Capture(ctx, framecall.Target{Scope: string(extension.ComponentScopeSession), Reference: sessionID.String()})
	if err != nil {
		return "", err
	}
	ctx, err = framecall.WithInvocation(ctx, invocation)
	if err != nil {
		return "", err
	}
	reader, err := read.ImplementQuery(func(ctx context.Context, request pluginsdk.DocumentRange) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return identified.Read(document, request)
	})
	if err != nil {
		return "", err
	}
	var body bytes.Buffer
	var reported pluginsdk.DocumentIdentity
	err = borrowed.Query(ctx, location.ContributionID.String(), func(ctx context.Context, service frame.Service) error {
		var err error
		reported, err = render.Query(ctx, service, identified, func(_ context.Context, chunk string) error {
			if err := pluginsdk.ValidateRenderedChunk(body.Len(), len(chunk)); err != nil {
				return err
			}
			body.WriteString(chunk)
			return nil
		})
		return err
	}, reader)
	if err != nil {
		return "", err
	}
	if reported != pluginsdk.IdentifyDocument(body.Bytes()) {
		return "", errRenderUnconfirmed
	}
	return body.String(), nil
}
