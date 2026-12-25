package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	rpc "github.com/Tangerg/flame/plugins/github/internal/contract"
	contractwire "github.com/Tangerg/flame/plugins/github/internal/wire"

	frame "github.com/Tangerg/frame/sdk/go"
)

func TestUnknownGitHubWriteNeverRedispatchesAfterRestart(t *testing.T) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range []string{"transport", "server", "malformed", "commit", "redirect", "deadline"} {
		t.Run(failure, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempt := calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != "/repos/owner/repo/issues" {
					t.Errorf("unexpected GitHub request: %s %s", r.Method, r.URL.Path)
				}
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					t.Error(err)
					return
				}
				if attempt == 1 {
					switch failure {
					case "transport":
						panic(http.ErrAbortHandler)
					case "server":
						http.Error(w, "processing uncertain", http.StatusBadGateway)
						return
					case "malformed":
						w.WriteHeader(http.StatusCreated)
						_, _ = io.WriteString(w, `{"number":42}`)
						return
					case "redirect":
						http.Redirect(w, r, "/unexpected", http.StatusFound)
						return
					case "deadline":
						<-r.Context().Done()
						return
					}
				}
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, `{"id":4200,"number":42,"title":"Inspected issue","body":"Original content","state":"open","labels":[],"assignees":[],"html_url":"https://github.com/owner/repo/issues/42","user":{"login":"author"},"updated_at":"2026-10-20T00:00:00Z"}`)
			}))
			defer upstream.Close()
			path := filepath.Join(t.TempDir(), "github.db")
			owner := openGitHub(t, upstream, path, "")
			c := owner.connector
			if failure == "deadline" {
				c.http.Timeout = time.Second
			}
			if failure == "commit" {
				if err := c.store.db.RunInTx(t.Context(), func(ctx context.Context) error {
					_, err := c.store.db.Executor(ctx).ExecContext(ctx, `CREATE TRIGGER refuse_settlement BEFORE UPDATE OF reply ON commands WHEN NEW.reply IS NOT NULL BEGIN SELECT RAISE(FAIL,'fixture commit failed'); END`)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			input := contractwire.CreateIssueInput{Repository: "owner/repo", Title: "Original"}
			_, err := githubResult(t, owner, contracts.CreateIssue, "original", input)
			if err == nil {
				t.Fatal("uncertain write invented success")
			}
			if _, known := frame.RefusalOf(err); known {
				t.Fatalf("uncertain write became a definite refusal: %v", err)
			}
			if calls.Load() != 1 {
				t.Fatalf("uncertain request was retried: %d", calls.Load())
			}
			if failure == "commit" {
				if err := c.store.db.RunInTx(t.Context(), func(ctx context.Context) error {
					_, err := c.store.db.Executor(ctx).ExecContext(ctx, `DROP TRIGGER refuse_settlement`)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			owner.stop()
			owner = openGitHub(t, upstream, path, "")
			if _, err := githubResult(t, owner, contracts.CreateIssue, "original", input); err == nil || calls.Load() != 1 {
				t.Fatalf("restart redispatched unknown command: calls=%d %v", calls.Load(), err)
			}
			if _, err := githubReceipt(t, owner, contracts.CreateIssue, "original", input); !errors.Is(err, frame.ErrOutcomeUnknown) || calls.Load() != 1 {
				t.Fatalf("receipt lookup invented an outcome: calls=%d %v", calls.Load(), err)
			}
			changed := contractwire.CreateIssueInput{Repository: "owner/repo", Title: "Different"}
			_, err = githubResult(t, owner, contracts.CreateIssue, "original", changed)
			refusal, known := frame.RefusalOf(err)
			if !known || refusal.Code != "command_conflict" || calls.Load() != 1 {
				t.Fatalf("unknown identity was rebound: calls=%d %v", calls.Load(), err)
			}
		})
	}
}
