package mcp

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	sdk "github.com/Tangerg/go-sdk/mcp"
	coremetadata "github.com/Tangerg/scope/core/metadata"
)

const InvocationMetadataKey = "io.github.tangerg.flame/invocation"

// ToolContextMetadataKey carries the calling owner's plugin.ToolContext on a Tool call.
const ToolContextMetadataKey = "io.github.tangerg.flame/tool-context.v1"

type invocationKey struct{}

func WithInvocation(ctx context.Context, invocation framecall.Invocation) (context.Context, error) {
	if err := invocation.Validate(); err != nil {
		return nil, err
	}
	return context.WithValue(ctx, invocationKey{}, invocation), nil
}

func InvocationFromContext(ctx context.Context) (framecall.Invocation, error) {
	invocation, found := ctx.Value(invocationKey{}).(framecall.Invocation)
	if !found {
		return framecall.Invocation{}, errors.New("plugin: calling-owner invocation is required")
	}
	return invocation, invocation.Validate()
}

func invocationMetadata(ctx context.Context, metadata sdk.ParamsBase) (sdk.ParamsBase, error) {
	invocation, found := ctx.Value(invocationKey{}).(framecall.Invocation)
	if !found {
		return metadata, nil
	}
	if supplied, present := metadata.Meta[InvocationMetadataKey]; present {
		var value framecall.Invocation
		if err := json.Unmarshal(supplied, &value, json.RejectUnknownMembers(true)); err != nil || value != invocation {
			return sdk.ParamsBase{}, errors.New("plugin: metadata cannot replace its calling-owner context")
		}
	}
	metadata.Meta = sdk.Meta(coremetadata.Map(metadata.Meta).Clone())
	if err := metadata.Set(InvocationMetadataKey, invocation); err != nil {
		return sdk.ParamsBase{}, err
	}
	return metadata, nil
}

func bindInvocationMetadata(ctx context.Context, metadata sdk.Meta, method *frame.Method) (context.Context, error) {
	value, found := metadata[InvocationMetadataKey]
	if !found {
		return ctx, nil
	}
	var invocation framecall.Invocation
	if err := json.Unmarshal(value, &invocation, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	if owner, present := ctx.Value(invocationKey{}).(framecall.Invocation); present {
		if invocation != owner {
			return nil, errors.New("plugin: callback cannot replace its calling-owner context")
		}
		return ctx, nil
	}
	if method != nil && method.Name() != ReceiptMethod && invocation.Target.Scope != method.Descriptor().Target {
		return nil, errors.New("plugin: invocation target differs from the method contract")
	}
	return WithInvocation(ctx, invocation)
}
