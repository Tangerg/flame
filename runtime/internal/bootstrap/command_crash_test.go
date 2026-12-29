package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	modernsqlite "modernc.org/sqlite"
)

type commandCrashPoint string

const (
	noCommandCrash    commandCrashPoint = ""
	crashAfterClaim   commandCrashPoint = "claim"
	crashAfterReceipt commandCrashPoint = "receipt_write"
	crashAfterCommit  commandCrashPoint = "receipt_commit"
)

const (
	receiptWrite  = "receipt write"
	receiptCommit = "receipt commit"
)

// A file rollback records its decision inside the workspace transaction.
// Intercept the actual SQLite write so both kinds of rollback share this cut.
func receiptCrashStores(t *testing.T, key, cut string) *persistence.Bundle {
	t.Helper()
	if cut == receiptCommit {
		return openProtocolStores(t)
	}
	if cut != receiptWrite {
		t.Fatalf("unknown receipt crash point %q", cut)
	}
	if err := modernsqlite.RegisterScalarFunction("crash_before_receipt", 1, func(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if args[0] == key {
			os.Exit(commandCrashExit)
		}
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	stores := openProtocolStores(t)
	questionCrashDatabase(t, stores.DataDirectory, `CREATE TRIGGER receipt_write_crash
        BEFORE UPDATE OF payload ON idempotency_records BEGIN SELECT crash_before_receipt(NEW.key); END`)
	return stores
}

type observedReceiptCommit struct {
	delivery.CommandStore
	commandID string
	after     func(context.Context) error
}

func observeReceiptCommit(t *testing.T, host *Instance, key string, after func(context.Context) error) {
	t.Helper()
	store := host.application.delivery.Store
	ctx := operation.Bind(t.Context(), store.StoreIdentity().Scope(t.Context()), key)
	host.application.delivery.Store = observedReceiptCommit{store, operation.Identity(ctx), after}
}

func (c observedReceiptCommit) Transact(ctx context.Context, write func(context.Context) error) error {
	if err := c.CommandStore.Transact(ctx, write); err != nil {
		return err
	}
	if operation.Identity(ctx) == c.commandID {
		return c.after(ctx)
	}
	return nil
}

func crashOnReceiptCommit(context.Context) error {
	os.Exit(commandCrashExit)
	return nil
}

func holdReceiptCommit(t *testing.T, host *Instance, key string) (<-chan struct{}, chan<- struct{}) {
	t.Helper()
	committed, release := make(chan struct{}), make(chan struct{})
	observeReceiptCommit(t, host, key, func(ctx context.Context) error {
		close(committed)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	return committed, release
}

type embeddingRoleCrashStore struct {
	delivery.CommandStore

	phase commandCrashPoint
}

func (s embeddingRoleCrashStore) Claim(ctx context.Context, claim operation.ReplayClaim, owner operation.SettlementOwner, settlement []byte) (operation.ReplayRecord, bool, error) {
	record, claimed, err := s.CommandStore.Claim(ctx, claim, owner, settlement)
	if err == nil && claimed && claim.Key == clearEmbeddingRoleKey && s.phase == crashAfterClaim {
		os.Exit(commandCrashExit)
	}
	return record, claimed, err
}

func (s embeddingRoleCrashStore) Complete(ctx context.Context, record operation.ReplayRecord) (operation.ReplayRecord, error) {
	settled, err := s.CommandStore.Complete(ctx, record)
	if err == nil && record.Key == clearEmbeddingRoleKey && s.phase == crashAfterReceipt {
		os.Exit(commandCrashExit)
	}
	return settled, err
}

const embeddingRoleCrashVariable = "FLAME_TEST_EMBEDDING_ROLE_CRASH"
const clearEmbeddingRoleKey = "clear-original-embedding-role"

var originalEmbeddingRole = protocol.SessionModel{Provider: "openai-compatible", Model: "original-embedding"}

func chooseOriginalEmbeddingRole(t *testing.T, stores *persistence.Bundle) {
	t.Helper()
	setting, err := stores.EmbeddingRole.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	setting.Selection = testsupport.MustModelSelection(originalEmbeddingRole.Provider, originalEmbeddingRole.Model)
	if _, err := stores.EmbeddingRole.Replace(t.Context(), setting); err != nil {
		t.Fatal(err)
	}
}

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
	chooseOriginalEmbeddingRole(t, stores)
	host := assembleTestRuntime(t, protocolRuntimeConfig(t, stores, newReplyStub("unused")))
	switch phase {
	case crashAfterClaim, crashAfterReceipt:
		host.application.delivery.Store = embeddingRoleCrashStore{CommandStore: stores.Idempotency, phase: phase}
	case crashAfterCommit:
		observeReceiptCommit(t, host, clearEmbeddingRoleKey, crashOnReceiptCommit)
	default:
		t.Fatalf("unknown embedding role crash point %q", phase)
	}
	serveProtocolRuntime(t, host)
	current, err := readModelRole(t.Context(), host.Endpoint(), protocol.RoleEmbedding)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "client-version"), []byte(current.Version), 0o600); err != nil {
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
	original := protocol.SessionModel{Provider: "anthropic", Model: "claude-opus-5"}
	first, err := selectModelRole(ctx, endpoint, protocol.RoleUtility, original, "utility-initial-selection")
	if err != nil {
		t.Fatal(err)
	}
	clearing := protocol.RoleModel{Role: protocol.RoleUtility, Version: first.Version}
	const key = "clear-original-utility-role"
	expectRole := func(want *protocol.RoleModel) {
		t.Helper()
		current, err := readModelRole(ctx, endpoint, protocol.RoleUtility)
		if err != nil || current == nil || current.Version != want.Version ||
			!reflect.DeepEqual(current.Model, want.Model) {
			t.Fatalf("live utility role = %+v, %v, want %+v", current, err, want)
		}
	}
	allowReceipt := refuseCommandReceipt(t, home)
	result, err := writeModelRole(ctx, endpoint, clearing, key)
	allowReceipt()
	if result != nil || err == nil {
		t.Fatalf("clear utility role with a refused receipt = %+v, %v", result, err)
	}
	expectRole(first)
	cleared, err := writeModelRole(ctx, endpoint, clearing, key)
	if err != nil || cleared == nil || cleared.Model != nil || cleared.Version == first.Version {
		t.Fatalf("original clear command = %+v, %v", cleared, err)
	}
	expectRole(cleared)
	latest, err := selectModelRole(ctx, endpoint, protocol.RoleUtility, original, "utility-reselect-original")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writeModelRole(ctx, endpoint, clearing, "stale-clear-utility-role"); !errors.Is(err, protocol.ErrVersionConflict) {
		t.Fatalf("old version cleared a reselected model: %v", err)
	}
	if result, err := writeModelRole(ctx, endpoint, clearing, key); err != nil || result == nil || *result != *cleared {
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
	chooseOriginalEmbeddingRole(t, stores)
	host := assembleTestRuntime(t, protocolRuntimeConfig(t, stores, newReplyStub("unused")))
	committed, release := holdReceiptCommit(t, host, clearEmbeddingRoleKey)
	serveProtocolRuntime(t, host)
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
