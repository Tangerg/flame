package bootstrap

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	"github.com/Tangerg/scope/models/catalog"
)

func TestRunReleasesItsModelLeaseOnce(t *testing.T) {
	t.Run("completion", func(t *testing.T) { testRunModelLeaseRelease(t, false) })
	t.Run("shutdown_during_call", func(t *testing.T) { testRunModelLeaseRelease(t, true) })
}

func testRunModelLeaseRelease(t *testing.T, stopDuringCall bool) {
	t.Helper()
	enteredModel, exitedModel := make(chan struct{}), make(chan struct{})
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, _ *chat.Request) (*chat.Response, error) {
		if stopDuringCall {
			close(enteredModel)
			<-ctx.Done()
			close(exitedModel)
			return nil, context.Cause(ctx)
		}
		return completedTextResponse("work finished"), nil
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	resolver := &countedModelLeases{staticTestChatResolver: staticTestChatResolver{client: &client, pricing: testsupport.Unpriced()}}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = resolver
	runtime := poMCPOpen(t, cfg)
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Verify model lease release"}}, fixtureCommandKey("lease-session")).(*protocol.SessionInfo)
	events := observeBefore(t, t.Context(), runtime.api, session.ID)
	result := runtime.Endpoint().Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Finish the work."}},
	}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("lease-run")})
	started, err := result.Response[*protocol.Started](delivery.RunsStart.String())
	if err == nil {
		events.rootID = started.RunID
	}
	if err != nil {
		t.Fatal(err)
	}
	if stopDuringCall {
		waitForSignal(t, enteredModel, "the model call to begin")
	} else {
		awaitBoundary(t, events, "the completed Run's observation")
		finished := runtime.must(delivery.RunsGet, getRunRequest(t, runtime.api, started.RunID), "").(*protocol.RunDetail).Run
		if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Run did not complete: %+v", finished)
		}
	}
	runtime.close()
	if stopDuringCall {
		waitForSignal(t, exitedModel, "the model call to exit on shutdown")
	}
	if acquired, released := resolver.acquisitions.Load(), resolver.releases.Load(); acquired != 1 || released != 1 {
		t.Fatalf("provider resolved %d model leases and received %d releases", acquired, released)
	}
}

type countedModelLeases struct {
	staticTestChatResolver
	acquisitions atomic.Int32
	releases     atomic.Int32
}

func (r *countedModelLeases) OpenChat(_ context.Context, selection flamemodel.Selection, _ provider.Provider) (modeladapter.ResolvedChat, error) {
	r.acquisitions.Add(1)
	return modeladapter.NewResolvedChat(r.client, nil, testsupport.ModelFacts(selection), r.pricing,
		func(context.Context) error { r.releases.Add(1); return nil },
	)
}

type staticTestChatResolver struct {
	client   *chatclient.Client
	metadata *catalog.Model
	pricing  accounting.Pricing
}

func testChatResolver(client chatclient.Client) modelProviderAdapters {
	return staticTestChatResolver{client: &client, pricing: testsupport.Unpriced()}
}

func (r staticTestChatResolver) OpenChat(
	_ context.Context,
	selection flamemodel.Selection,
	_ provider.Provider,
) (modeladapter.ResolvedChat, error) {
	metadata := testsupport.ModelFacts(selection)
	if r.metadata != nil && r.metadata.ID == selection.Model() {
		metadata = r.metadata
	}
	return testsupport.OfflineChat(r.client, nil, metadata, r.pricing)
}

func (r staticTestChatResolver) RestoreChat(ctx context.Context, selection flamemodel.Selection, _ *modeladapter.ProviderCapture) (modeladapter.ResolvedChat, error) {
	return r.OpenChat(ctx, selection, provider.Provider{})
}

func (r staticTestChatResolver) Profiles(_ context.Context, filter string) (map[string]*modeladapter.BoundProfile, error) {
	result := map[string]*modeladapter.BoundProfile{}
	for _, id := range []string{"anthropic", "openai", "deepseek", "alibaba"} {
		if filter != "" && filter != id {
			continue
		}
		entries := catalog.Models(id)
		if len(entries) == 0 {
			continue
		}
		result[id] = &modeladapter.BoundProfile{Implementation: provider.Implementation{Source: extension.ContributionSource{InstallationID: "offline", Release: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Contribution: "providers"}}, Profile: modelprovider.Profile{ID: id, Authentication: modelprovider.KeyOptional, ModelSource: modelprovider.BundledModels, DefaultModel: entries[0].ID, Models: entries}}
	}
	return result, nil
}

func (staticTestChatResolver) RemoteModels(context.Context, extension.ContributionSource, provider.Provider) ([]string, error) {
	return nil, errors.New("unexpected model discovery")
}

func (staticTestChatResolver) Verify(context.Context, extension.ContributionSource, provider.Provider) error {
	return errors.New("unexpected connection verification")
}

func (staticTestChatResolver) OpenEmbedding(context.Context, flamemodel.Selection, provider.Provider) (modeladapter.ResolvedEmbedding, error) {
	return modeladapter.ResolvedEmbedding{}, errors.New("unexpected embedding")
}

func (r staticTestChatResolver) Profile(ctx context.Context, id string) (modeladapter.BoundProfile, error) {
	profiles, err := r.Profiles(ctx, id)
	if err != nil {
		return modeladapter.BoundProfile{}, err
	}
	if profile := profiles[id]; profile != nil {
		return *profile, nil
	}
	return modeladapter.BoundProfile{}, errors.New("unsupported test provider")
}

func (r staticTestChatResolver) CheckSource(ctx context.Context, id string, source extension.ContributionSource) error {
	profile, err := r.Profile(ctx, id)
	if err != nil {
		return err
	}
	if profile.Implementation.Source != source {
		return errors.New("test provider source changed")
	}
	return nil
}
