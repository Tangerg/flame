package main

import (
	"context"
	"errors"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/google/uuid"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

type remoteInputs struct{ host frame.Service }

func (r remoteInputs) Conversation(ctx context.Context) (skilllearning.Conversation, error) {
	method, err := skilllearning.ConversationMethod()
	if err != nil {
		return skilllearning.Conversation{}, err
	}
	return method.Query(ctx, r.host, struct{}{})
}

func (r remoteInputs) ReadSkill(ctx context.Context, name string) (skilllearning.ReadResult, error) {
	method, err := skilllearning.ReadSkillMethod()
	if err != nil {
		return skilllearning.ReadResult{}, err
	}
	return method.Query(ctx, r.host, skilllearning.ReadSkill{Name: name})
}

func (r remoteInputs) Complete(ctx context.Context, system, user string) (string, error) {
	if len(system)+len(user) > skilllearning.MaxModelInputBytes {
		return "", errors.New("skill learning: model input exceeds its limit")
	}
	client, err := chatclient.New(chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		return pluginsdk.CallModel(ctx, r.host, uuid.NewString(), request)
	}))
	if err != nil {
		return "", err
	}
	outputTokens := skilllearning.MaxModelOutputTokens
	return client.Output(ctx, &chat.Request{Messages: []chat.Message{chat.NewSystemMessage(system), chat.NewUserMessage(chat.NewTextPart(user))}, Options: chat.Options{MaxOutputTokens: &outputTokens}}, chatclient.Text())
}

func (r remoteInputs) admitMined(ctx context.Context, proposal skilllearning.Proposal) (bool, error) {
	method, err := skilllearning.AdmitMethod()
	if err != nil {
		return false, err
	}
	admission, err := method.Query(ctx, r.host, proposal)
	return admission.Accepted, err
}
