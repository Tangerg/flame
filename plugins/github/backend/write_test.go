package main

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	rpc "github.com/Tangerg/flame/plugins/github/internal/contract"
	contractwire "github.com/Tangerg/flame/plugins/github/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func createIssue(t *testing.T, b *githubBackend, method frame.TypedMethod[contractwire.CreateIssueInput, contractwire.Issue], id string, input contractwire.CreateIssueInput) error {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: id, Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "github-owner"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = method.Command(ctx, b.exports[contribution], id, input)
	return err
}

func TestUnknownGitHubWriteNeverRedispatchesAfterRestart(t *testing.T) {
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range []string{"transport", "server", "malformed", "commit", "redirect", "deadline"} {
		t.Run(failure, func(t *testing.T) {
			path, token := filepath.Join(t.TempDir(), "github.db"), "private-write-fixture-token"
			calls := 0
			transport := roundTrip(func(*http.Request) (*http.Response, error) {
				calls++
				switch failure {
				case "transport":
					return nil, errors.New("fixture: response lost after upstream accepted")
				case "server":
					return upstream(502, "upstream processing uncertain", nil), nil
				case "malformed":
					return upstream(201, `{"number":42}`, nil), nil
				case "redirect":
					return upstream(302, "", http.Header{"Location": {"https://other.example/credential"}}), nil
				case "deadline":
					return nil, context.DeadlineExceeded
				default:
					return upstream(201, issueJSON, nil), nil
				}
			})
			owner := openGitHub(t, path, transport, &token, "", nil)
			c := owner.connector
			if failure == "commit" {
				if err := c.store.db.RunInTx(t.Context(), func(ctx context.Context) error {
					_, err := c.store.db.Executor(ctx).ExecContext(ctx, `CREATE TRIGGER refuse_settlement BEFORE UPDATE OF reply ON commands WHEN NEW.reply IS NOT NULL BEGIN SELECT RAISE(FAIL,'fixture commit failed'); END`)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			input := contractwire.CreateIssueInput{Repository: "owner/repo", Title: "Original"}
			err := createIssue(t, owner, contracts.CreateIssue, "original", input)
			if err == nil {
				t.Fatal("uncertain write invented success")
			}
			if _, known := errors.AsType[*frame.Refusal](err); known {
				t.Fatalf("uncertain write became a definite refusal: %v", err)
			}
			if calls != 1 {
				t.Fatalf("uncertain request was retried: %d", calls)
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
			owner = openGitHub(t, path, roundTrip(func(*http.Request) (*http.Response, error) { calls++; return upstream(201, issueJSON, nil), nil }), &token, "", nil)
			if err := createIssue(t, owner, contracts.CreateIssue, "original", input); err == nil || calls != 1 {
				t.Fatalf("restart redispatched unknown command: calls=%d %v", calls, err)
			}
			if _, found := githubReceipt(t, owner, contracts.CreateIssue, "original", input); found || calls != 1 {
				t.Fatalf("receipt lookup invented an outcome: found=%v calls=%d", found, calls)
			}
			changed := contractwire.CreateIssueInput{Repository: "owner/repo", Title: "Different"}
			err = createIssue(t, owner, contracts.CreateIssue, "original", changed)
			refusal, known := errors.AsType[*frame.Refusal](err)
			if !known || refusal.Code != "command_conflict" || calls != 1 {
				t.Fatalf("unknown identity was rebound: calls=%d %v", calls, err)
			}
		})
	}
}
