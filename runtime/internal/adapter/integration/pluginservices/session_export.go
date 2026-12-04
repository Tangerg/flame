package pluginservices

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"iter"

	"github.com/Tangerg/flame/packages/go-sdk/identity"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (c *CommandCalls) RenderSessionMarkdown(ctx context.Context, sessionID identity.SessionID, document []byte) (_ string, returned error) {
	contract, err := pluginsdk.SessionMarkdownContract()
	if err != nil {
		return "", err
	}
	location, borrow, err := contributionSession(ctx, c.framework, c.installations, c.selections, c.pool, contract)
	if err != nil {
		return "", err
	}
	defer func() { returned = errors.Join(returned, borrow.Close()) }()
	ctx = borrow.Context()
	actor, err := operation.Capture(ctx, framecall.Target{Scope: string(extension.ComponentScopeSession), Reference: sessionID.String()})
	if err != nil {
		return "", err
	}
	ctx, err = pluginmcp.WithInvocation(ctx, actor)
	if err != nil {
		return "", err
	}
	identity := pluginsdk.IdentifyDocument(document)
	if err := identity.Validate(); err != nil {
		return "", err
	}
	read, err := pluginsdk.ReadDocumentRangeMethod()
	if err != nil {
		return "", err
	}
	callback, err := pluginmcp.NewCallback(read, nil, func(ctx context.Context, req pluginmcp.Command[pluginsdk.DocumentRange]) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return identity.Read(document, req.Input)
	})
	if err != nil {
		return "", err
	}
	session := borrow.Session()
	grant, release, err := c.pool.OpenCallbacks(ctx, location.ServerID, session, mcp.CallbackPayloadBytes, callback)
	if err != nil {
		return "", err
	}
	defer release()
	service, err := pluginmcp.ResolveCapability(ctx, session, location.Export, contract)
	if err != nil {
		return "", err
	}
	render, err := pluginsdk.RenderSessionMarkdownMethod()
	if err != nil {
		return "", err
	}
	method, err := service.Method(render.Descriptor().Name)
	if err != nil {
		return "", err
	}
	input, err := framevalue.EncodeJSON(identity)
	if err != nil {
		return "", err
	}
	return readRenderedDocument(c.pool.Stream(ctx, location.ServerID, session, method, "", input, grant))
}

func readRenderedDocument(source iter.Seq2[pluginmcp.StreamValue[jsontext.Value, jsontext.Value], error]) (string, error) {
	var body bytes.Buffer
	var finished bool
	for value, err := range source {
		if err != nil {
			return "", err
		}
		if finished {
			return "", pluginmcp.ErrStreamUnconfirmed
		}
		encodedChunk, isChunk := value.Chunk()
		encodedResult, isResult := value.Result()
		switch {
		case isChunk:
			var chunk string
			if err := json.Unmarshal(encodedChunk, &chunk); err != nil {
				return "", err
			}
			if err := pluginsdk.ValidateRenderedChunk(body.Len(), len(chunk)); err != nil {
				return "", err
			}
			body.WriteString(chunk)
		case isResult:
			var result pluginsdk.DocumentIdentity
			if err := json.Unmarshal(encodedResult, &result, json.RejectUnknownMembers(true)); err != nil {
				return "", err
			}
			if result != pluginsdk.IdentifyDocument(body.Bytes()) {
				return "", pluginmcp.ErrStreamUnconfirmed
			}
			finished = true
		default:
			return "", pluginmcp.ErrStreamUnconfirmed
		}
	}
	if !finished {
		return "", pluginmcp.ErrStreamUnconfirmed
	}
	return body.String(), nil
}
