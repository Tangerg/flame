package adapter

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/scope/core/chat"
)

const (
	probeTimeout                   = 4 * time.Second
	verificationExchangeTimeout    = 30 * time.Second
	maximumModelProbeResponseBytes = 1 << 20
	maximumRemoteModelCount        = 4096
)

type modelLister interface {
	ListModels(context.Context, int, int64) ([]string, error)
}

func (d Definition) listModels(ctx context.Context, client Client) ([]string, error) {
	if d.Profile.ModelSource != modelprovider.EndpointModels {
		return nil, errors.New("model: provider uses the published model catalog")
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if d.Discover != nil {
		return d.Discover(ctx, client)
	}
	model, err := d.Chat(ctx, client, chat.Options{})
	if err != nil {
		return nil, err
	}
	discovery, ok := model.(modelLister)
	if !ok {
		return nil, fmt.Errorf("model: provider %q has no model discovery capability", d.Profile.ID)
	}
	return advertisedModels(ctx, discovery)
}

// WithModelListProbe is only suitable when the list requires authentication.
func (d Definition) WithModelListProbe() Definition {
	d.Verify = d.modelProbe(false)
	return d
}

// WithChatProbe permits a billable generation if the binding cannot list models.
func (d Definition) WithChatProbe() Definition {
	d.Verify = d.modelProbe(true)
	return d
}

func (d Definition) modelProbe(allowGeneration bool) func(context.Context, Client) error {
	return func(ctx context.Context, client Client) error {
		model, err := d.Chat(ctx, client, chat.Options{Model: d.Profile.DefaultModel})
		if err != nil {
			return err
		}
		if discovery, ok := model.(modelLister); ok {
			ctx, cancel := context.WithTimeout(ctx, probeTimeout)
			defer cancel()
			_, err = advertisedModels(ctx, discovery)
			return err
		}
		if !allowGeneration {
			return modelprovider.VerificationUnsupported
		}
		ctx, cancel := context.WithTimeout(ctx, verificationExchangeTimeout)
		defer cancel()
		_, err = chat.Collect(exchange(ctx, model, &chat.Request{Messages: []chat.Message{chat.NewUserMessage(chat.NewTextPart("ping"))}, Options: chat.Options{Model: d.Profile.DefaultModel}}))
		return err
	}
}

func advertisedModels(ctx context.Context, discovery modelLister) ([]string, error) {
	ids, err := discovery.ListModels(ctx, maximumRemoteModelCount, maximumModelProbeResponseBytes)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := flamemodel.NewIdentity(id); err != nil {
			return nil, fmt.Errorf("model: advertised model identity %q: %w", id, err)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}
