package main

import (
	"context"
	"errors"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/google/uuid"

	"github.com/Tangerg/flame/plugins/memory/internal/coordination"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

type remoteModels struct {
	host  frame.Service
	space string
}

func (r remoteModels) Complete(ctx context.Context, prompt coordination.Prompt) (string, error) {
	if err := prompt.Validate(); err != nil {
		return "", err
	}
	client, err := chatclient.New(chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		return pluginsdk.CallModel(ctx, r.host, uuid.NewString(), request)
	}))
	if err != nil {
		return "", err
	}
	return client.Output(ctx, &chat.Request{Messages: []chat.Message{chat.NewSystemMessage(prompt.SystemPrompt), chat.NewUserMessage(chat.NewTextPart(prompt.UserPrompt))}, Options: chat.Options{MaxOutputTokens: &prompt.MaxOutputTokens}}, chatclient.Text())
}

func (r remoteModels) ID() string { return r.space }

func (r remoteModels) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	result, err := pluginsdk.CallTextEmbedding(ctx, r.host, uuid.NewString(), texts)
	if err != nil {
		return nil, err
	}
	if result.Space != r.space {
		return nil, errors.New("memory: embedding space differs from the captured model")
	}
	return result.Vectors, nil
}
