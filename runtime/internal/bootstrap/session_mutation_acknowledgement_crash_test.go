package bootstrap

import (
	"database/sql/driver"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	modernsqlite "modernc.org/sqlite"
)

const (
	sessionMutationKey  = "original-session-mutation"
	mutatedSessionTitle = "Original command title"
	laterSessionTitle   = "Later session title"
	sessionAckWrite     = "receipt write"
	sessionAckCommitted = "receipt commit"
)

type sessionMutationCrashInput struct {
	Method  delivery.Name  `json:"method"`
	Request jsontext.Value `json:"request"`
}

func TestSessionMutationAcknowledgementCrashHelper(t *testing.T) {
	cut := os.Getenv("FLAME_TEST_SESSION_MUTATION_ACK_CUT")
	if cut == "" {
		return
	}
	if cut == sessionAckWrite {
		if err := modernsqlite.RegisterScalarFunction("test_crash_session_mutation_ack", 0, func(_ *modernsqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := os.ReadFile(os.Getenv("FLAME_TEST_SESSION_MUTATION_ACK_INPUT"))
	if err != nil {
		t.Fatal(err)
	}
	var input sessionMutationCrashInput
	if err := json.Unmarshal(encoded, &input); err != nil {
		t.Fatal(err)
	}
	request := decodeSessionMutationCrashInput(t, input)
	host, api, stores := openProtocolRuntime(t, newReplyStub("unused"))
	endpoint := host.Endpoint()
	switch cut {
	case sessionAckWrite:
		questionCrashDatabase(t, os.Getenv("FLAME_HOME"), `CREATE TRIGGER session_mutation_ack_crash
			BEFORE UPDATE OF payload ON idempotency_records BEGIN SELECT test_crash_session_mutation_ack(); END`)
	case sessionAckCommitted:
		endpoint, err = delivery.NewEndpoint(api.handler, delivery.EndpointConfig{
			Lifetime:         t.Context(),
			IdempotencyStore: atomicReceiptCommitCrashStore{ReplayStore: stores.Idempotency},
			ValidateStorage:  stores.ValidateDirectory,
		})
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unknown mutation cut %q", cut)
	}
	result := endpoint.Invoke(t.Context(), input.Method, request, protocol.CommandOptions{IdempotencyKey: sessionMutationKey})
	t.Fatalf("session mutation did not reach the acknowledgement cut: %+v", result.Failure)
}

func decodeSessionMutationCrashInput(t *testing.T, input sessionMutationCrashInput) any {
	t.Helper()
	switch input.Method {
	case delivery.SessionsUpdate:
		return decodeCrashRequest[protocol.UpdateSessionRequest](t, input.Request)
	case delivery.SessionsDelete:
		return decodeCrashRequest[protocol.DeleteSessionRequest](t, input.Request)
	case "history.restore":
		return decodeCrashRequest[protocol.Confirmation](t, input.Request)
	default:
		t.Fatalf("unknown mutation %q", input.Method)
		return nil
	}
}

func decodeCrashRequest[T any](t *testing.T, data jsontext.Value) T {
	t.Helper()
	var request T
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	return request
}

func TestSessionMutationAcknowledgementsSurviveProcessCrash(t *testing.T) {
	for _, method := range []delivery.Name{delivery.SessionsUpdate, delivery.SessionsDelete, "history.restore"} {
		t.Run(string(method), func(t *testing.T) {
			for _, cut := range []string{sessionAckWrite, sessionAckCommitted} {
				t.Run(cut, func(t *testing.T) { testSessionMutationAcknowledgementCrash(t, method, cut) })
			}
		})
	}
}

func testSessionMutationAcknowledgementCrash(t *testing.T, method delivery.Name, cut string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	first, api, _ := openProtocolRuntime(t, newReplyStub("unused"))
	ctx := t.Context()
	original, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Before command"}})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := api.exportArchive(ctx, original.ID)
	if err != nil || archive == nil {
		t.Fatalf("export original Session: %+v, %v", archive, err)
	}
	if _, err := api.command[*protocol.Rule](ctx, "rules.put", protocol.PutRuleRequest{RulesVersion: reviewedPolicy(t, api).RulesVersion, Spec: protocol.RuleSpec{
		RuleScope: protocol.RuleScope{Scope: protocol.ApprovalRuleScopeSession, ScopeID: original.ID},
		Tool:      reviewedBuiltin(t, api, builtin.Shell), Subject: protocol.MatchSubject{Kind: protocol.ApprovalSubjectExact, Field: protocol.MatchCommand, WorkspaceID: original.WorkspaceID, Value: "printf original"}, Decision: protocol.ApprovalRuleDecisionAllow,
	}}); err != nil {
		t.Fatal(err)
	}
	request := sessionMutationCrashRequest(t, first.Endpoint(), method, original, *archive)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	parameters, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(sessionMutationCrashInput{Method: method, Request: parameters})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "session-mutation.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	requireCrash(t, "TestSessionMutationAcknowledgementCrashHelper", "FLAME_TEST_SESSION_MUTATION_ACK_CUT="+cut, "FLAME_TEST_SESSION_MUTATION_ACK_INPUT="+path)
	if cut == sessionAckWrite {
		questionCrashDatabase(t, home, "DROP TRIGGER session_mutation_ack_crash")
	}

	restarted, api, _ := openProtocolRuntime(t, newReplyStub("unused"))
	endpoint := restarted.Endpoint()
	meta := protocol.CommandOptions{IdempotencyKey: sessionMutationKey}
	checkGrants := func(want int) {
		t.Helper()
		rules, err := api.query[*protocol.RuleSet](ctx, "rules.list", protocol.ListRulesRequest{SessionID: original.ID})
		if err != nil || len(rules.Data) != want {
			t.Fatalf("Session grants after %s: %+v, %v, want %d", method, rules, err, want)
		}
	}
	if cut == sessionAckWrite {
		checkGrants(1)
		current, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: original.ID})
		if err != nil || current.Title != original.Title || current.Version != original.Version {
			t.Fatalf("mutation moved the Session before its receipt committed: %+v, %v", current, err)
		}
		expectSessionMutationReceipt(t, method, endpoint.Invoke(ctx, method, request, meta), original)
	}

	var later *protocol.Session
	current, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: original.ID})
	if method == delivery.SessionsDelete {
		if !errors.Is(err, protocol.ErrNotFound) {
			t.Fatalf("committed deletion left its original Session: %+v, %v", current, err)
		}
		artifact := *archive
		artifact.Session.Title = laterSessionTitle
		restored, err := restoreArchive(ctx, endpoint, artifact)
		if err != nil {
			t.Fatal(err)
		}
		later = &restored.Session
	} else {
		if err != nil || current.Title != mutatedSessionTitle || current.Version == "" || current.Version == original.Version {
			t.Fatalf("the committed mutation lost its title or revision: %+v, %v", current, err)
		}
		later, err = api.command[*protocol.Session](ctx, "sessions.update", protocol.UpdateSessionRequest{
			SessionID: original.ID, Version: current.Version, Title: new(laterSessionTitle),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if method == delivery.SessionsUpdate {
		checkGrants(1)
	} else {
		checkGrants(0)
	}
	for range 2 {
		expectSessionMutationReceipt(t, method, endpoint.Invoke(ctx, method, request, meta), original)
	}
	other, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Different Session"}})
	if err != nil {
		t.Fatal(err)
	}
	different := *archive
	different.Session.ID = other.ID
	changed := sessionMutationCrashRequest(t, endpoint, method, other, different)
	if result := endpoint.Invoke(ctx, method, changed, meta); !errors.Is(result.Failure, protocol.ErrKeyConflict) {
		t.Fatalf("changed request reused the original key: %+v", result)
	}
	current, err = api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: original.ID})
	if err != nil || current.Title != later.Title || current.Version != later.Version {
		t.Fatalf("replayed receipt changed a later Session version: %+v, %v", current, err)
	}
}

func sessionMutationCrashRequest(t *testing.T, endpoint *delivery.Endpoint, method delivery.Name, session *protocol.SessionInfo, archive protocol.Archive) any {
	switch method {
	case delivery.SessionsUpdate:
		return protocol.UpdateSessionRequest{
			SessionID: session.ID, Version: session.Version, Title: new(mutatedSessionTitle),
		}
	case delivery.SessionsDelete:
		return deletionFrom(session.SessionCard)
	case "history.restore":
		archive.Session.Title = mutatedSessionTitle
		return reviewArchive(t, endpoint, archive, session.WorkspaceID)
	default:
		panic("unknown fixture Session mutation")
	}
}

func expectSessionMutationReceipt(t *testing.T, method delivery.Name, result protocol.OperationResult, original *protocol.SessionInfo) {
	t.Helper()
	if result.Failure != nil {
		t.Fatalf("same command could not return its original receipt: %v", result.Failure)
	}
	if method == delivery.SessionsDelete {
		if removed, ok := result.Value.(*protocol.Removed); !ok || removed.ID != original.ID || removed.RemovedAt.IsZero() {
			t.Fatalf("delete receipt = %+v, want removal identity and commit time", result.Value)
		}
		return
	}
	var session *protocol.Session
	switch value := result.Value.(type) {
	case *protocol.Session:
		session = value
	case *protocol.Restored:
		session = &value.Session
	default:
		t.Fatalf("unexpected Session receipt type: %T", result.Value)
	}
	if session == nil || session.ID != original.ID || session.Title != mutatedSessionTitle || session.Version == "" || session.Version == original.Version {
		t.Fatalf("receipt drifted to a later Session: %+v", session)
	}
}
