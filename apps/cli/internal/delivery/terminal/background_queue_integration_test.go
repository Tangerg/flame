package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func refuseStartRetirement(t *testing.T, ctx context.Context, directory string) func() {
	t.Helper()
	db := inspectSessionWorkbench(t, directory)
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER keep_starts
		BEFORE DELETE ON starts
		BEGIN SELECT RAISE(ABORT, 'start retirement refused'); END`); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if _, err := db.ExecContext(ctx, "DROP TRIGGER keep_starts"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBackgroundQueueRecordsTheStartBeforeSendingTheNextPrompt(t *testing.T) {
	for _, result := range []string{"accepted", "overtaken"} {
		t.Run(result, func(t *testing.T) {
			provider, respond := runtimefixture.PausedInteractiveModel(t)
			second, release := make(chan context.Context, 1), make(chan struct{})
			var calls atomic.Int32
			conn, source := terminalProxy(t, provider, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
				if req.Header.Get("X-Method") == "runs.start" && calls.Add(1) == 2 && result == "overtaken" {
					hold := heldSessionRead{captured: second, release: release}
					if hold.wait(req.Context()) != nil {
						return
					}
				}
				next.ServeHTTP(w, req)
			})
			directory := t.TempDir()
			config := sessionNavigationConfig(conn, source)
			config.OpenWorkbench = persistentTestWorkbench(directory)
			host, _, store := runUIFromConfig(t, config)
			host.Shows(t, "Ask flame")
			invokeTerminalAction(t, host, "/rename Report")
			host.Shows(t, "Flame  Report")
			prompts := []string{"review now", "explain the details", "send a final summary"}
			invokeTerminalAction(t, host, prompts[0])
			host.Shows(t, "working")
			invokeTerminalAction(t, host, prompts[1])
			host.Shows(t, "1 queued")
			invokeTerminalAction(t, host, prompts[2])
			host.Shows(t, "2 queued")
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			waitForTerminalState(t, ctx, "the opening prompt receipt", func() (bool, error) {
				return !store().Queue().Sending(source.ID), nil
			})
			invokeTerminalAction(t, host, "/new")
			host.Shows(t, "Quick actions")
			resumeWrites := refuseStartRetirement(t, ctx, directory)
			respond()
			before := prompts[:2]
			want := prompts
			commands := int32(len(prompts))
			warning := "could not record an agent's prompt"
			if result == "overtaken" {
				awaitSessionRead(t, ctx, second, "the next Start")
				target, err := conn.PrepareStart(ctx, authoring.Destination{SessionID: source.ID})
				if err != nil {
					t.Fatal(err)
				}
				const competing = "another client"
				if _, err := conn.StartRun(authoring.StartRun{
					Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: competing}},
				}).Begin(ctx, conn.NewCommand()); err != nil {
					t.Fatal(err)
				}
				before = []string{prompts[0], competing}
				want = slices.Insert(slices.Clone(prompts), 1, competing)
				// The competing Start wins. Our refused prompt gets one new attempt.
				commands += 2
				warning = "could not return an agent's prompt"
				waitForPromptOrder(t, ctx, conn, source.ID, before)
				close(release)
			} else {
				waitForPromptOrder(t, ctx, conn, source.ID, before)
			}
			host.Shows(t, warning)
			if start, pending := store().Queue().PendingStart(source.ID); !pending || start.Prompt.Message.Text != prompts[1] || store().Queue().WaitingCount(source.ID) != 1 {
				t.Fatalf("unexpected prompt after the failed write: %+v, pending = %v", start, pending)
			}
			resumeWrites()
			waitForPromptOrder(t, ctx, conn, source.ID, want)
			waitForTerminalState(t, ctx, "the final receipt", func() (bool, error) {
				return !store().Queue().Sending(source.ID) && store().Queue().WaitingCount(source.ID) == 0, nil
			})
			if got := calls.Load(); got != commands {
				t.Fatalf("Start calls = %d, want %d", got, commands)
			}
		})
	}
}

func TestReopenedQueueKeepsTheStartLookupUntilItCanBeSaved(t *testing.T) {
	for _, visit := range []string{"stay", "leave"} {
		t.Run(visit, func(t *testing.T) {
			resume := make(chan struct{})
			provider := httptest.NewServer(runtimefixture.StreamReply(t, resume))
			t.Cleanup(provider.Close)
			var starts, lookups atomic.Int32
			reads, release := make(chan context.Context, 1), make(chan struct{})
			conn, source := terminalProxy(t, provider.URL, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
				switch req.Header.Get("X-Method") {
				case "runs.start":
					if starts.Add(1) == 1 {
						next.ServeHTTP(httptest.NewRecorder(), req)
						<-req.Context().Done()
						return
					}
				case "commands.get":
					lookups.Add(1)
					hold := heldSessionRead{captured: reads, release: release}
					if hold.wait(req.Context()) != nil {
						return
					}
				}
				next.ServeHTTP(w, req)
			})
			directory := t.TempDir()
			config := sessionNavigationConfig(conn, source)
			config.OpenWorkbench = persistentTestWorkbench(directory)
			host, stop, _ := runUIFromConfig(t, config)
			host.Shows(t, "Ask flame")
			invokeTerminalAction(t, host, "/rename Research")
			host.Shows(t, "Flame  Research")
			prompts := []string{"inspect this change", "follow with a summary"}
			invokeTerminalAction(t, host, prompts[0])
			host.Shows(t, "Inspecting")
			stop()

			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			host, _, store := runUIFromConfig(t, config)
			host.Shows(t, "❯ "+prompts[0])
			awaitSessionRead(t, ctx, reads, "the pending Start")
			resumeWrites := refuseStartRetirement(t, ctx, directory)
			close(release)
			host.Shows(t, "could not record your prompt")
			invokeTerminalAction(t, host, prompts[1])
			host.Shows(t, "1 queued")
			if visit == "leave" {
				invokeTerminalAction(t, host, "/new")
				host.Shows(t, "Quick actions")
			}
			close(resume)
			waitForPromptOrder(t, ctx, conn, source.ID, prompts[:1])
			if _, pending := store().Queue().PendingStart(source.ID); !pending {
				t.Fatal("the old Start was not kept during the write failure")
			}
			resumeWrites()
			waitForPromptOrder(t, ctx, conn, source.ID, prompts)
			if lookups.Load() != 1 || starts.Load() != 2 {
				t.Fatalf("lookups = %d, starts = %d", lookups.Load(), starts.Load())
			}
			if visit == "leave" {
				host.Shows(t, "Quick actions")
				host.Hides(t, prompts[1])
			} else {
				host.Shows(t, "❯ "+prompts[1])
				host.Hides(t, "could not record your prompt")
			}
		})
	}
}
