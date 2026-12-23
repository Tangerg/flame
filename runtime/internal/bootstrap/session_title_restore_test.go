package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/planworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"

	sqlite3 "modernc.org/sqlite"
	sqlite3lib "modernc.org/sqlite/lib"
)

func TestRefusedHistoryChangePreservesOriginalGeneratedTitle(t *testing.T) {
	const (
		provider  = "openai"
		model     = "gpt-5.6-sol"
		wantTitle = "Title From Original History"
	)
	type titleAttempt struct {
		started chan struct{}
		proceed chan struct{}
		titles  atomic.Int32
	}
	var active atomic.Pointer[titleAttempt]
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/responses/input_tokens"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"object":"response.input_tokens","input_tokens":16}`)
		case strings.HasSuffix(r.URL.Path, "/responses"):
			attempt := active.Load()
			if attempt == nil {
				t.Error("generation began before the test admitted a Run")
				http.Error(w, "unexpected call", http.StatusBadRequest)
				return
			}
			var request struct {
				Tools []jsontext.Value `json:"tools"`
			}
			if err := json.UnmarshalRead(r.Body, &request); err != nil {
				t.Error(err)
				http.Error(w, "unreadable request", http.StatusBadRequest)
				return
			}
			text := "Original work completed"
			if len(request.Tools) == 0 {
				if attempt.titles.Add(1) != 1 {
					t.Error("unexpected additional title call")
					http.Error(w, "unexpected call", http.StatusBadRequest)
					return
				}
				close(attempt.started)
				select {
				case <-attempt.proceed:
				case <-r.Context().Done():
					return
				}
				text = wantTitle
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: %s\n\n", fmt.Sprintf(`{"type":"response.output_text.delta","item_id":"message","output_index":0,"content_index":0,"delta":%q}`, text))
			_, _ = fmt.Fprintf(w, "data: %s\n\n", fmt.Sprintf(`{"type":"response.completed","response":{"id":"answer","model":%q,"status":"completed","output":[{"type":"message","id":"message","role":"assistant","content":[{"type":"output_text","text":%q}]}],"usage":{"input_tokens":7,"output_tokens":3}}}`, model, text))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(provider, model)
	runtime := poMCPOpen(t, cfg)
	activateModelProviders(runtime)
	activateSessionTitles(runtime)
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, provider).Version,
		Provider:   provider,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, "configure-title-provider")
	if _, err := selectModelRole(t.Context(), runtime.Endpoint(), protocol.RoleUtility, protocol.SessionModel{Provider: provider, Model: model}, "utility-title-selection"); err != nil {
		t.Fatal(err)
	}

	db, err := persistencefixture.OpenRawSQL(cfg.stores.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	for _, test := range []struct {
		name        string
		refuseWrite bool
		want        error
		mutate      func(context.Context, protocol.Archive) error
	}{
		{
			name: "Plan author refused restore", want: protocol.ErrUnavailable,
			mutate: func(ctx context.Context, artifact protocol.Archive) error {
				id := identity.DigestStrings("plan", artifact.Session.ID).String()
				contract := testsupport.Must(planworkflow.Contract())
				author := protocol.Source{InstallationID: "f630f241-28b4-4fba-89bb-ddac2710a683", Release: identity.DigestStrings("withdrawn").String(), ContributionID: "plan", Contract: contract.Config().Reference, ContractDigest: contract.Identity().Digest().String()}
				artifact.Plan = &protocol.Plan{SessionID: artifact.Session.ID, UpdatedAt: artifact.Session.UpdatedAt, PlanRef: protocol.PlanRef{ID: id, Version: id + ".1", Author: author}, Steps: []protocol.PlanStep{{ID: "step-1", Description: "Review restored checklist", Status: protocol.PlanStatusPending}}}
				_, err := restoreArchive(ctx, runtime.Endpoint(), artifact)
				return err
			},
		},
		{
			name: "restore transaction failed", refuseWrite: true,
			mutate: func(ctx context.Context, artifact protocol.Archive) error {
				_, err := restoreArchive(ctx, runtime.Endpoint(), artifact)
				return err
			},
		},
		{
			name: "delete transaction failed", refuseWrite: true,
			mutate: func(ctx context.Context, artifact protocol.Archive) error {
				_, err := runtime.api.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, runtime.api, artifact.Session.ID))
				return err
			},
		},
		{
			name: "rollback transaction failed", refuseWrite: true,
			mutate: func(ctx context.Context, artifact protocol.Archive) error {
				_, err := callSessionRollback(ctx, runtime.Endpoint(), reviewRollback(t, runtime.Endpoint(), artifact.Session.ID, "", protocol.RollbackHistory), "discard-stale-title-history")
				return err
			},
		},
	} {
		if !t.Run(test.name, func(t *testing.T) {
			attempt := &titleAttempt{started: make(chan struct{}), proceed: make(chan struct{})}
			active.Store(attempt)
			releaseTitle := sync.OnceFunc(func() { close(attempt.proceed) })
			t.Cleanup(releaseTitle)
			ctx := t.Context()
			session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{})
			if err != nil {
				t.Fatal(err)
			}
			empty, err := runtime.api.exportArchive(ctx, session.ID)
			if err != nil || empty == nil {
				t.Fatalf("export empty Session: %v", err)
			}
			run, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Inspect the original history."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, "original Run to settle")
			select {
			case <-attempt.started:
			case <-ctx.Done():
				t.Fatal("utility provider did not begin the original title call")
			}

			if test.refuseWrite {
				if _, err := db.ExecContext(ctx, `CREATE TRIGGER refuse_title_history BEFORE DELETE ON runs BEGIN SELECT RAISE(ABORT, 'title history write refused'); END`); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if _, err := db.Exec("DROP TRIGGER refuse_title_history"); err != nil {
						t.Error(err)
					}
				}()
			}
			err = test.mutate(ctx, *empty)
			if test.refuseWrite {
				refusal, ok := errors.AsType[*sqlite3.Error](err)
				if !ok || refusal.Code() != sqlite3lib.SQLITE_CONSTRAINT_TRIGGER {
					t.Fatalf("expected storage to refuse the history write, got %v", err)
				}
			} else if !errors.Is(err, test.want) {
				t.Fatalf("history mutation = %v, want %v", err, test.want)
			}
			if _, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, runtime.api, run.RunID)); err != nil {
				t.Fatalf("refused mutation changed the original Run: %v", err)
			}
			releaseTitle()
			if err := runtime.lifetime.runEffectTasks.Drain(ctx); err != nil {
				t.Fatal(err)
			}
			titled, err := runtime.api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
			if err != nil || titled.Title != wantTitle {
				t.Fatalf("Session = %+v, %v, want original title %q", titled, err, wantTitle)
			}
		}) {
			break
		}
	}
}
