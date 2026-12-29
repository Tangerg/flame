package bootstrap

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func activateSessionTitles(runtime *poMCPRuntime) {
	runtime.t.Helper()
	activateWorkflow(runtime, filepath.Join(firstPartyPackages, "trajectory"), "session-title", pluginsdk.SessionTitleReference, "session-title")
}

func TestSessionIsNamedWhileItsFirstRunStillWorks(t *testing.T) {
	const generatedTitle = "Parser Average Bug"
	t.Setenv("FLAME_HOME", disttest.TempDirectory(t))
	finishWork := make(chan struct{})
	model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse(generatedTitle), nil
		}
		select {
		case <-finishWork:
			return completedTextResponse("Fixed the average."), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	host, api, _ := openProtocolRuntime(t, model)
	activateSessionTitles(&poMCPRuntime{t: t, Instance: host, api: api})
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	created, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, created.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Why is the average NaN?"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.lifetime.runEffectTasks.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	named, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: created.ID})
	if err != nil || named.Title != generatedTitle {
		t.Fatalf("Session during its first Run = %+v, %v, want title %q", named, err, generatedTitle)
	}
	working, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: created.Key(), RunID: started.RunID})
	if err != nil || working.Run.Outcome != nil {
		t.Fatalf("Run while its Session is named = %+v, %v, want unfinished", working, err)
	}
	close(finishWork)
	awaitBoundary(t, events, "first Run to finish")
}

func TestSessionTitleDoesNotAdoptTheFirstRowOfAnAnswer(t *testing.T) {
	const opening = "Compare hourly visits"
	const table = "| Date | 06:00 | 07:00 |\n| --- | ---: | ---: |\n| May 1 | 14 | 31 |"
	t.Setenv("FLAME_HOME", disttest.TempDirectory(t))
	// The title model can follow the opening request instead of naming it.
	model := chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		return completedTextResponse(table), nil
	})
	host, api, _ := openProtocolRuntime(t, model)
	activateSessionTitles(&poMCPRuntime{t: t, Instance: host, api: api})
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	created, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	input := []protocol.InputBlock{{Kind: protocol.InputText, Text: opening + ".\nReturn only a table."}}
	_, events, err := api.startObserved(ctx, created.ID, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "table reply")
	if err := host.lifetime.runEffectTasks.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	named, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: created.ID})
	if err != nil || named.Title != opening {
		t.Fatalf("Session after table reply = %+v, %v, want title %q", named, err, opening)
	}
}

func TestGeneratedSessionTitleFollowsItsOriginalHistory(t *testing.T) {
	const generatedTitle = "Title From Original History"
	const manualTitle = "My chosen title"
	for _, test := range []struct {
		name      string
		mutate    func(context.Context, *testing.T, *protocolFixture, *delivery.Endpoint, protocol.Archive, string) error
		wantTitle string
	}{
		{
			name: "restore history",
			mutate: func(ctx context.Context, _ *testing.T, _ *protocolFixture, endpoint *delivery.Endpoint, empty protocol.Archive, _ string) error {
				_, err := restoreArchive(ctx, endpoint, empty)
				return err
			},
		},
		{
			name: "delete and reimport",
			mutate: func(ctx context.Context, _ *testing.T, api *protocolFixture, endpoint *delivery.Endpoint, empty protocol.Archive, _ string) error {
				if _, err := api.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, api, empty.Session.ID)); err != nil {
					return err
				}
				_, err := restoreArchive(ctx, endpoint, empty)
				return err
			},
		},
		{
			name: "rollback history",
			mutate: func(ctx context.Context, t *testing.T, api *protocolFixture, endpoint *delivery.Endpoint, empty protocol.Archive, originalRunID string) error {
				_, err := callSessionRollback(ctx, endpoint, reviewRollback(t, endpoint, empty.Session.ID, "", protocol.RollbackHistory), "discard-original-title-history")
				return err
			},
		},
		{
			name: "rollback keeps original Run",
			mutate: func(ctx context.Context, t *testing.T, api *protocolFixture, endpoint *delivery.Endpoint, empty protocol.Archive, originalRunID string) error {
				followup, events, err := api.startObserved(ctx, empty.Session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "A follow-up to discard."}}, nil)
				if err != nil {
					return err
				}
				awaitBoundary(t, events, "follow-up Run to finish")
				result, err := callSessionRollback(ctx, endpoint, reviewRollback(t, endpoint, empty.Session.ID, originalRunID, protocol.RollbackHistory), "discard-followup-title-history")
				if err == nil && (result.Draft == nil || result.Draft.RunID != followup.RunID) {
					t.Fatalf("rollback returned the wrong follow-up: %+v", result)
				}
				return err
			},
			wantTitle: generatedTitle,
		},
		{
			name: "edit favorite",
			mutate: func(ctx context.Context, _ *testing.T, api *protocolFixture, endpoint *delivery.Endpoint, empty protocol.Archive, _ string) error {
				current, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: empty.Session.ID})
				if err != nil {
					return err
				}
				_, err = endpoint.Call[protocol.SetFavoriteRequest, *protocol.Preferences](ctx, delivery.SessionsSetFavorite, protocol.SetFavoriteRequest{
					SessionID: current.ID, Preferences: protocol.Preferences{Version: current.Preferences.Version, Favorite: true},
				}, protocol.CommandOptions{IdempotencyKey: "set-favorite-while-naming"})
				return err
			},
			wantTitle: generatedTitle,
		},
		{
			name: "explicit title",
			mutate: func(ctx context.Context, _ *testing.T, api *protocolFixture, _ *delivery.Endpoint, empty protocol.Archive, _ string) error {
				current, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: empty.Session.ID})
				if err != nil {
					return err
				}
				_, err = api.command[*protocol.Session](ctx, "sessions.update", protocol.UpdateSessionRequest{
					SessionID: current.ID, Version: current.Version, Title: new(manualTitle),
				})
				return err
			},
			wantTitle: manualTitle,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			home := disttest.TempDirectory(t)
			t.Setenv("FLAME_HOME", home)
			titleEntered := make(chan struct{}, 1)
			releaseTitle := make(chan struct{})
			model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
				if len(request.Tools) != 0 {
					return completedTextResponse("Original work completed."), nil
				}
				select {
				case titleEntered <- struct{}{}:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				select {
				case <-releaseTitle:
					return completedTextResponse(generatedTitle), nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			})
			host, api, _ := openProtocolRuntime(t, model)
			activateSessionTitles(&poMCPRuntime{t: t, Instance: host, api: api})
			ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
			defer cancel()
			if _, err := selectModelRole(ctx, host.Endpoint(), protocol.RoleUtility, protocol.SessionModel{Provider: "anthropic", Model: "claude-opus-5"}, "utility-title-selection"); err != nil {
				t.Fatal(err)
			}
			created, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
			if err != nil {
				t.Fatal(err)
			}
			empty, err := api.exportArchive(ctx, created.ID)
			if err != nil || empty == nil {
				t.Fatalf("export empty Session: %v", err)
			}
			started, events, err := api.startObserved(ctx, created.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Inspect original history."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, "originating Run to finish")
			select {
			case <-titleEntered:
			case <-ctx.Done():
				t.Fatal("utility model did not begin generating the title")
			}
			// A later follow-up may start another model request. Count only the
			// calls that Runtime had made by the title boundary.
			until := time.Now().UTC()
			usage := func() protocol.UsageSummary {
				t.Helper()
				report, err := api.query[*protocol.UsageReport](ctx, "usage.report", protocol.UsageReportRequest{Until: &until})
				if err != nil {
					t.Fatal(err)
				}
				return report.Totals
			}
			before := usage()
			if err := test.mutate(ctx, t, api, host.Endpoint(), *empty, started.RunID); err != nil {
				t.Fatal(err)
			}
			updated, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: created.ID})
			if err != nil {
				t.Fatal(err)
			}
			close(releaseTitle)
			if err := host.lifetime.runEffectTasks.Drain(ctx); err != nil {
				t.Fatal(err)
			}
			after := usage()
			ended := func(usage protocol.UsageSummary) int64 { return usage.Completed + usage.Failed + usage.Unknown }
			if after.Calls != before.Calls || ended(after) != ended(before)+1 {
				t.Fatalf("the original title call must end exactly once: before=%+v after=%+v", before, after)
			}
			select {
			case <-titleEntered:
				t.Fatal("a second title generation started while the original title was pending")
			default:
			}
			settled, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: created.ID})
			if err != nil || settled.Title != test.wantTitle || settled.Preferences != updated.Preferences {
				t.Fatalf("settled Session = %+v, %v, want title %q and favorite %t", settled, err, test.wantTitle, updated.Preferences.Favorite)
			}
			if changed := settled.Version != updated.Version; changed != (test.wantTitle == generatedTitle) {
				t.Fatalf("settled Session version = %q after %q, title = %q", settled.Version, updated.Version, settled.Title)
			}
		})
	}
}
