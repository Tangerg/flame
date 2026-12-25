package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type commandCrashPoint string

const (
	noCommandCrash    commandCrashPoint = ""
	crashAfterClaim   commandCrashPoint = "claim"
	crashAfterReceipt commandCrashPoint = "receipt_write"
	crashAfterCommit  commandCrashPoint = "receipt_commit"
)

type atomicReceiptCommitCrashStore struct{ operation.ReplayStore }

func (s atomicReceiptCommitCrashStore) Transact(ctx context.Context, write func(context.Context) error) error {
	if err := s.ReplayStore.Transact(ctx, write); err != nil {
		return err
	}
	os.Exit(commandCrashExit)
	return nil
}

type pausedReceiptCommit struct {
	operation.ReplayStore
	commandID string
	committed chan<- struct{}
	release   <-chan struct{}
}

func (s pausedReceiptCommit) Transact(ctx context.Context, write func(context.Context) error) error {
	if err := s.ReplayStore.Transact(ctx, write); err != nil {
		return err
	}
	if operation.Identity(ctx) != s.commandID {
		return nil
	}
	close(s.committed)
	select {
	case <-s.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type commandCrashStore struct {
	operation.ReplayStore

	phase commandCrashPoint
}

func (s commandCrashStore) Claim(ctx context.Context, claim operation.ReplayClaim, owner operation.SettlementOwner, settlement []byte) (operation.ReplayRecord, bool, error) {
	record, claimed, err := s.ReplayStore.Claim(ctx, claim, owner, settlement)
	if err == nil && claimed && s.phase == crashAfterClaim {
		os.Exit(commandCrashExit)
	}
	return record, claimed, err
}

func (s commandCrashStore) Complete(ctx context.Context, record operation.ReplayRecord) (operation.ReplayRecord, error) {
	settled, err := s.ReplayStore.Complete(ctx, record)
	if err == nil && s.phase == crashAfterReceipt {
		os.Exit(commandCrashExit)
	}
	return settled, err
}

const embeddingRoleCrashVariable = "FLAME_TEST_EMBEDDING_ROLE_CRASH"
const clearEmbeddingRoleKey = "clear-original-embedding-role"

var originalEmbeddingRole = protocol.SessionModel{Provider: "openai-compatible", Model: "original-embedding"}

func readModelRole(ctx context.Context, endpoint *delivery.Endpoint, kind protocol.ModelRole) (*protocol.RoleModel, error) {
	return endpoint.Call[protocol.GetModelRoleRequest, *protocol.RoleModel](ctx, delivery.ModelsRole, protocol.GetModelRoleRequest{Role: kind}, protocol.CommandOptions{})
}

func writeModelRole(ctx context.Context, endpoint *delivery.Endpoint, next protocol.RoleModel, key string) (*protocol.RoleModel, error) {
	return endpoint.Call[protocol.RoleModel, *protocol.RoleModel](ctx, delivery.ModelsSetRole, next, protocol.CommandOptions{IdempotencyKey: key})
}

func selectModelRole(ctx context.Context, endpoint *delivery.Endpoint, kind protocol.ModelRole, model protocol.SessionModel, key string) (*protocol.RoleModel, error) {
	role, err := readModelRole(ctx, endpoint, kind)
	if err != nil {
		return nil, err
	}
	return writeModelRole(ctx, endpoint, protocol.RoleModel{Role: kind, Version: role.Version, Model: &model}, key)
}

func clearEmbeddingRole(ctx context.Context, endpoint *delivery.Endpoint, version string) (*protocol.RoleModel, error) {
	return writeModelRole(ctx, endpoint, protocol.RoleModel{Role: protocol.RoleEmbedding, Version: version}, clearEmbeddingRoleKey)
}

func TestEmbeddingRoleCrashHelper(t *testing.T) {
	phase := commandCrashPoint(os.Getenv(embeddingRoleCrashVariable))
	if phase == noCommandCrash {
		return
	}
	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	role, err := flamemodel.New(originalEmbeddingRole.Provider, originalEmbeddingRole.Model)
	if err != nil {
		t.Fatal(err)
	}
	if err := stores.EmbeddingRole.Seed(t.Context(), role); err != nil {
		t.Fatal(err)
	}
	host := assembleTestRuntime(t, protocolRuntimeConfig(t, stores, newReplyStub("unused")))
	api, err := protocolHandler(host, home)
	if err != nil {
		t.Fatal(err)
	}
	var replay operation.ReplayStore
	switch phase {
	case crashAfterClaim, crashAfterReceipt:
		replay = commandCrashStore{ReplayStore: stores.Idempotency, phase: phase}
	case crashAfterCommit:
		replay = atomicReceiptCommitCrashStore{ReplayStore: stores.Idempotency}
	default:
		t.Fatalf("unknown embedding role crash point %q", phase)
	}
	if err := startTestRuntimeWithReplayStore(t, host, api, stores, replay); err != nil {
		t.Fatal(err)
	}
	current, err := readModelRole(t.Context(), host.Endpoint(), protocol.RoleEmbedding)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "client-version"), []byte(current.Version), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = clearEmbeddingRole(t.Context(), host.Endpoint(), current.Version)
	t.Fatalf("crash point %s was not reached: %v", phase, err)
}

func TestEmbeddingRoleAndItsReceiptSurviveAbruptProcessExit(t *testing.T) {
	for _, phase := range []commandCrashPoint{crashAfterClaim, crashAfterReceipt, crashAfterCommit} {
		t.Run(string(phase), func(t *testing.T) {
			home := disttest.TempDirectory(t)
			t.Setenv("FLAME_HOME", home)
			requireCrash(t, "TestEmbeddingRoleCrashHelper", embeddingRoleCrashVariable+"="+string(phase))
			host, _, _ := openProtocolRuntime(t, newReplyStub("unused"))
			version, err := os.ReadFile(filepath.Join(home, "client-version"))
			if err != nil {
				t.Fatal(err)
			}
			current, err := readModelRole(t.Context(), host.Endpoint(), protocol.RoleEmbedding)
			if err != nil || current == nil {
				t.Fatalf("embedding role after crash: %v", err)
			}
			if phase == crashAfterCommit {
				if current.Model != nil || current.Version == string(version) {
					t.Fatalf("committed clear was lost: %+v", current)
				}
			} else if !reflect.DeepEqual(current.Model, &originalEmbeddingRole) || current.Version != string(version) {
				t.Fatalf("uncommitted clear was visible: %+v", current)
			}
			if phase == crashAfterCommit {
				questionCrashDatabase(t, home, `CREATE TRIGGER refuse_repeated_embedding_change
					BEFORE UPDATE ON embedding_role
					BEGIN SELECT RAISE(ABORT, 'embedding role already settled'); END`)
			}
			if result, err := clearEmbeddingRole(t.Context(), host.Endpoint(), string(version)); err != nil || result == nil || result.Model != nil || result.Version == string(version) {
				t.Fatalf("original clear command = %+v, %v", result, err)
			}
			if current, err := readModelRole(t.Context(), host.Endpoint(), protocol.RoleEmbedding); err != nil || current == nil || current.Model != nil {
				t.Fatalf("embedding role after replay = %+v, %v, want unconfigured", current, err)
			}
		})
	}
}

func TestUtilityRolePublishesOnlyCommittedChanges(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	host, _, _ := openProtocolRuntime(t, newReplyStub("unused"))
	ctx := t.Context()
	endpoint := host.Endpoint()
	original := protocol.SessionModel{Provider: "anthropic", Model: "claude-opus-5", Options: []byte(`{}`)}
	first, err := selectModelRole(ctx, endpoint, protocol.RoleUtility, original, "utility-initial-selection")
	if err != nil {
		t.Fatal(err)
	}
	clear := protocol.RoleModel{Role: protocol.RoleUtility, Version: first.Version}
	const key = "clear-original-utility-role"
	expectRole := func(want *protocol.RoleModel) {
		t.Helper()
		current, err := readModelRole(ctx, endpoint, protocol.RoleUtility)
		if err != nil || current == nil || current.Version != want.Version ||
			!reflect.DeepEqual(current.Model, want.Model) {
			t.Fatalf("live utility role = %+v, %v, want %+v", current, err, want)
		}
	}
	unsupported := original
	unsupported.Options = []byte(`{"baseUrl":"https://untrusted.invalid"}`)
	if _, err := writeModelRole(ctx, endpoint, protocol.RoleModel{Role: protocol.RoleUtility, Version: first.Version, Model: &unsupported}, "reject-unknown-options"); !errors.Is(err, protocol.ErrInvalidParams) {
		t.Fatalf("unexpected model options changed the utility role: %v", err)
	}
	expectRole(first)
	allowReceipt := refuseCommandReceipt(t, home)
	result, err := writeModelRole(ctx, endpoint, clear, key)
	allowReceipt()
	if result != nil || err == nil {
		t.Fatalf("clear utility role with a refused receipt = %+v, %v", result, err)
	}
	expectRole(first)
	cleared, err := writeModelRole(ctx, endpoint, clear, key)
	if err != nil || cleared == nil || cleared.Model != nil || cleared.Version == first.Version {
		t.Fatalf("original clear command = %+v, %v", cleared, err)
	}
	expectRole(cleared)
	latest, err := selectModelRole(ctx, endpoint, protocol.RoleUtility, original, "utility-reselect-original")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writeModelRole(ctx, endpoint, clear, "stale-clear-utility-role"); !errors.Is(err, protocol.ErrVersionConflict) {
		t.Fatalf("old version cleared a reselected model: %v", err)
	}
	if result, err := writeModelRole(ctx, endpoint, clear, key); err != nil || result == nil || *result != *cleared {
		t.Fatalf("replayed clear command = %+v, %v", result, err)
	}
	expectRole(latest)
}

func TestEmbeddingRoleReadObservesCommittedSelection(t *testing.T) {
	home := disttest.TempDirectory(t)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stores.Close() })
	original, err := flamemodel.New(originalEmbeddingRole.Provider, originalEmbeddingRole.Model)
	if err != nil {
		t.Fatal(err)
	}
	if err := stores.EmbeddingRole.Seed(t.Context(), original); err != nil {
		t.Fatal(err)
	}
	host := assembleTestRuntime(t, protocolRuntimeConfig(t, stores, newReplyStub("unused")))
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	api, err := protocolHandler(host, home)
	if err != nil {
		t.Fatal(err)
	}
	committed, release := make(chan struct{}), make(chan struct{})
	commandID := operation.Identity(operation.Bind(t.Context(), stores.Idempotency.StoreIdentity().Scope(t.Context()), clearEmbeddingRoleKey))
	if err := startTestRuntimeWithReplayStore(t, host, api, stores, pausedReceiptCommit{stores.Idempotency, commandID, committed, release}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	before, err := readModelRole(ctx, host.Endpoint(), protocol.RoleEmbedding)
	if err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	go func() {
		_, err := clearEmbeddingRole(ctx, host.Endpoint(), before.Version)
		written <- err
	}()
	select {
	case <-committed:
	case err := <-written:
		t.Fatalf("clear role ended without reaching its commit: %v", err)
	case <-ctx.Done():
		t.Fatal("clear role did not commit")
	}
	current, err := readModelRole(ctx, host.Endpoint(), protocol.RoleEmbedding)
	close(release)
	if writeErr := <-written; writeErr != nil {
		t.Fatalf("clear embedding role: %v", writeErr)
	}
	if err != nil || current == nil || current.Model != nil {
		t.Fatalf("embedding role after commit = %+v, %v, want unconfigured", current, err)
	}
}

func refuseCommandReceipt(t *testing.T, home string) func() {
	t.Helper()
	questionCrashDatabase(t, home, `CREATE TRIGGER refuse_command_receipt
		BEFORE UPDATE OF payload ON idempotency_records
		BEGIN SELECT RAISE(ABORT, 'command receipt refused'); END`)
	return func() {
		t.Helper()
		questionCrashDatabase(t, home, "DROP TRIGGER refuse_command_receipt")
	}
}
