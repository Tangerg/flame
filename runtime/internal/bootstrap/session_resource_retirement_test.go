package bootstrap

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/infra/git"
	gitprocess "github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	runsapp "github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/sandbox"
	"github.com/Tangerg/scope/core/chat"
)

type retirementFixture struct {
	db          *persistencefixture.Stores
	stores      sessionStores
	coordinator *sessions.Coordinator
	gate        *ownership.Gate
	retirer     *sessions.ResourceRetirer
	resources   *retirementResources
	workspace   string
	root        string
}

func (f *retirementFixture) deleteSession(ctx context.Context, id string) error {
	entry, err := f.coordinator.Info(ctx, testsupport.MustSessionID(id))
	if err != nil {
		return err
	}
	target := sessions.DeleteTarget{SessionID: entry.Session.ID(), HistoryID: entry.HistoryID, Version: entry.Version()}
	if entry.LastRoot != nil {
		target.LatestRootID = entry.LastRoot.ID()
	}
	return f.coordinator.DeleteSession(ctx, target, func(ctx context.Context, write func(context.Context) (sessions.Removal, error)) error {
		_, err := write(ctx)
		return err
	})
}

func (f *retirementFixture) restoreSession(ctx context.Context, snapshot sessions.Snapshot) (sessions.Info, error) {
	var restored sessions.Info
	basis, err := f.coordinator.CheckRestore(ctx, snapshot)
	if err != nil {
		return restored, err
	}
	err = f.coordinator.RestoreSession(ctx, snapshot, basis, func(ctx context.Context, write func(context.Context) (sessions.Info, error)) error {
		var err error
		restored, err = write(ctx)
		return err
	})
	return restored, err
}

type retirementResources struct {
	*workspaceadapter.Checkpoints
	isolator                *workspaceadapter.Isolator
	dropErr, discardErr     error
	afterDrop, afterDiscard func()
}

func (r *retirementResources) DropSession(ctx context.Context, id identity.SessionID) error {
	if r.dropErr != nil {
		return r.dropErr
	}
	if err := r.Checkpoints.DropSession(ctx, testsupport.MustSessionID(id.String())); err != nil {
		return err
	}
	if r.afterDrop != nil {
		r.afterDrop()
	}
	return nil
}

func (r *retirementResources) Discard(id identity.SessionID) error {
	if r.discardErr != nil {
		return r.discardErr
	}
	if err := r.isolator.Discard(testsupport.MustSessionID(id.String())); err != nil {
		return err
	}
	if r.afterDiscard != nil {
		r.afterDiscard()
	}
	return nil
}

type retirementLedger struct {
	*persistence.ResourceRetirementStore
	beforeComplete func()
}

func (s retirementLedger) Complete(ctx context.Context, value sessions.ResourceRetirement) error {
	if s.beforeComplete != nil {
		s.beforeComplete()
	}
	return s.ResourceRetirementStore.Complete(ctx, value)
}

type retirementWrites struct {
	*persistence.SessionStores
	afterDelete func()
}

func (s retirementWrites) ApplyDelete(ctx context.Context, value sessions.DeletePlan) error {
	if err := s.SessionStores.ApplyDelete(ctx, value); err != nil {
		return err
	}
	if s.afterDelete != nil {
		s.afterDelete()
	}
	return nil
}

type retirementTransient struct{}

func (retirementTransient) QuiesceSession(identity.SessionID) error            { return nil }
func (retirementTransient) QuiesceWorkspace(string) error                      { return nil }
func (retirementTransient) ForgetSessionContext(identity.SessionID)            {}
func (retirementTransient) ForgetWorkspace(string)                             {}
func (retirementTransient) Release(context.Context, runsapp.ExecutorRef) error { return nil }

func openRetirementFixture(t *testing.T, root, cut string) *retirementFixture {
	t.Helper()
	db, err := persistencefixture.Open(t, t.Context(), filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	stores := newWriteSetStores(t, db.Bundle)
	isolator, err := workspaceadapter.NewIsolator(root, filepath.Join(db.DataDirectory, "sandbox"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := isolator.Close(); err != nil {
			t.Error(err)
		}
	})
	checkpoints, err := workspaceadapter.OpenCheckpoints(t.Context(), filepath.Join(db.DataDirectory, "checkpoints"), retirementGit(t))
	if err != nil {
		t.Fatal(err)
	}
	resources := &retirementResources{Checkpoints: checkpoints, isolator: isolator}
	ledger := retirementLedger{ResourceRetirementStore: db.ResourceRetirements}
	writes := retirementWrites{SessionStores: stores.SessionStores}
	crash := func() { os.Exit(77) }
	switch cut {
	case "commit":
		writes.afterDelete = crash
	case "checkpoints":
		resources.afterDrop = crash
	case "sandbox":
		resources.afterDiscard = crash
	case "completion":
		ledger.beforeComplete = crash
	}
	retirer, err := sessions.NewResourceRetirer(ledger,
		sessions.Cleanup{Resource: "checkpoints", Retire: resources.DropSession},
		sessions.Cleanup{Resource: "sandbox", Retire: func(_ context.Context, id identity.SessionID) error { return resources.Discard(id) }},
	)
	if err != nil {
		t.Fatal(err)
	}
	workspacePaths := workspaceadapter.Resolver{}
	gate, err := ownership.NewGate(ownership.GateConfig{
		TreesOverlap: filesystem.PathsOverlap,
		ResolveTree:  workspacePaths.CanonicalPath, SettleRetirement: retirer.SettleSession,
		WorkspaceRollbackPending: db.WorkspaceMutations.SessionPending,
	})
	if err != nil {
		t.Fatal(err)
	}
	coordinator, err := sessions.New(sessions.Dependencies{
		Sessions: stores.bundle.Sessions, Transcript: stores.bundle.Transcript, Interrupts: stores.bundle.Interrupts, Runs: stores.bundle.Runs, Now: time.Now,
		Snapshots: stores.SessionStores, Material: stores.SessionStores, Writes: writes,
		Plan:           sessions.PlanServices{Boundaries: stores.bundle.Plan, Replacements: mustPlanCoordinator(sessions.PlanDependencies{Store: stores.bundle.Plan, Now: time.Now})},
		TransientState: retirementTransient{}, ExecutionReleaser: retirementTransient{},
		Paths: workspacePaths, Projects: stores.bundle.Projects, Models: acceptedModelSelections{}, DefaultModelSelection: testsupport.MustModelSelection("anthropic", "claude"),
		Checkpoints: resources, Sandbox: resources, Goals: goals.NewSessionMutations(),
		Mutations: db.WorkspaceMutations, Retirer: retirer, Admissions: gate,
		NewID: newSessionID, NewRunID: newRunID, NewItemID: newItemID,
		Invalidations: func(invalidation.Notice) {}, RollbackReceipts: delivery.RollbackReceipt(stores.bundle.Idempotency),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &retirementFixture{db: db, stores: stores, coordinator: coordinator, gate: gate, retirer: retirer, resources: resources, workspace: filepath.Join(root, "project"), root: root}
}

func (f *retirementFixture) insertSessionWithRun(t *testing.T, sessionID, title, runID string) session.Session {
	t.Helper()
	at := time.Now().UTC()
	owner := testsupport.Must(session.New(session.Draft{
		ID: testsupport.MustSessionID(sessionID), Title: title, Workspace: testsupport.Must((workspaceadapter.Resolver{}).Bind(f.workspace)),
		Selection: f.coordinator.DefaultModelSelection(), CreatedAt: at,
	}))
	if err := f.stores.bundle.Sessions.Insert(t.Context(), owner); err != nil {
		t.Fatal(err)
	}
	finished := testsupport.Must(run.Restore(run.Snapshot{
		ID: testsupport.MustRunID(runID), SessionID: owner.ID(), ModelSelection: owner.Defaults().Selection,
		Lifecycle: run.Termination{Ending: run.Completed{}, FinishedAt: at, MessageMark: run.MessageMarkAt(0)},
		CreatedAt: at, UpdatedAt: at,
	}))
	if err := f.stores.bundle.Runs.Restore(t.Context(), sessions.HistoryRun{Run: finished}); err != nil {
		t.Fatal(err)
	}
	return owner
}

func (f *retirementFixture) seed(t *testing.T) sessions.Snapshot {
	t.Helper()
	if err := os.MkdirAll(f.workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", f.workspace, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	original := f.insertSessionWithRun(t, "ses_retirement", "original", "run_boundary")
	if err := f.stores.history.Seed(t.Context(), original.ID(), []chat.Message{chat.NewUserMessage(chat.NewTextPart("original history"))}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.workspace, "material.txt"), []byte("boundary\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.resources.Snapshot(t.Context(), original.ID(), f.workspace, testsupport.MustRunID("run_boundary")); err != nil {
		t.Fatal(err)
	}
	snapshot, err := f.stores.ReadSnapshot(t.Context(), original.ID())
	if err != nil {
		t.Fatal(err)
	}
	captured := snapshot.Session.Snapshot()
	captured.Title = "replacement"
	snapshot.Session = testsupport.Must(session.Restore(captured))
	return snapshot
}

func (f *retirementFixture) assertOriginalBoundary(t *testing.T) {
	t.Helper()
	current, err := f.stores.bundle.Sessions.Get(t.Context(), testsupport.MustSessionID("ses_retirement"))
	if err != nil || current.Title() != "original" {
		t.Fatalf("original Session = %+v, %v", current.Snapshot(), err)
	}
	history, err := f.stores.history.Read(t.Context(), current.ID())
	if err != nil || len(history) != 1 {
		t.Fatalf("original history = %+v, %v", history, err)
	}
	if err := os.WriteFile(filepath.Join(f.workspace, "material.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	evidence, err := f.resources.Review(t.Context(), current.ID(), f.workspace, testsupport.MustRunID("run_boundary"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.resources.Restore(t.Context(), current.ID(), f.workspace, testsupport.MustRunID("run_boundary"), evidence); err != nil {
		t.Fatalf("original file boundary lost: %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(f.workspace, "material.txt")); err != nil || string(body) != "boundary\n" {
		t.Fatalf("restored file = %q, %v", body, err)
	}
	if _, pending, err := f.stores.bundle.ResourceRetirements.Lookup(t.Context(), current.ID()); err != nil || pending {
		t.Fatalf("refused transaction authorized cleanup: %t, %v", pending, err)
	}
}

func TestSessionWriteRefusalPreservesRealFileCheckpoints(t *testing.T) {
	for _, operation := range []string{"delete", "restore", "conflicting run", "delete retirement insert", "restore retirement insert"} {
		t.Run(operation, func(t *testing.T) {
			f := openRetirementFixture(t, t.TempDir(), "")
			portable := f.seed(t)
			var err error
			if operation == "delete retirement insert" || operation == "restore retirement insert" {
				if _, err := f.db.ExecContext(t.Context(), `CREATE TRIGGER refuse_retirement BEFORE INSERT ON committed_session_resource_retirements BEGIN SELECT RAISE(ABORT, 'retirement refused'); END`); err != nil {
					t.Fatal(err)
				}
			}
			switch operation {
			case "delete retirement insert":
				err = f.deleteSession(t.Context(), "ses_retirement")
			case "restore retirement insert":
				_, err = f.restoreSession(t.Context(), portable)
			case "delete":
				if _, err := f.db.ExecContext(t.Context(), `CREATE TRIGGER refuse_delete BEFORE DELETE ON sessions BEGIN SELECT RAISE(ABORT, 'delete refused'); END`); err != nil {
					t.Fatal(err)
				}
				err = f.deleteSession(t.Context(), "ses_retirement")
			case "restore":
				if _, err := f.db.ExecContext(t.Context(), `CREATE TRIGGER refuse_restore BEFORE UPDATE ON sessions BEGIN SELECT RAISE(ABORT, 'restore refused'); END`); err != nil {
					t.Fatal(err)
				}
				_, err = f.restoreSession(t.Context(), portable)
			case "conflicting run":
				f.insertSessionWithRun(t, "ses_other", "other", "run_conflict")
				portable.Runs[0].Run = testsupport.Must(portable.Runs[0].Fork(portable.Session.ID(), testsupport.MustRunID("run_conflict"), run.Lineage{}))
				_, err = f.restoreSession(t.Context(), portable)
				if !errors.Is(err, run.ErrIdentityConflict) {
					t.Fatalf("restore conflict = %v", err)
				}
			}
			if err == nil {
				t.Fatal("write unexpectedly succeeded")
			}
			f.assertOriginalBoundary(t)
		})
	}
}

func TestCommittedResourceCleanupFailureFencesReplacement(t *testing.T) {
	for _, operation := range []string{"delete", "restore"} {
		for _, failing := range []string{"checkpoints", "sandbox"} {
			t.Run(operation+"/"+failing, func(t *testing.T) {
				f := openRetirementFixture(t, t.TempDir(), "")
				portable := f.seed(t)
				refusal := errors.New("owned resource cleanup refused")
				if failing == "checkpoints" {
					f.resources.dropErr = refusal
				} else {
					f.resources.discardErr = refusal
				}
				if operation == "delete" {
					if err := f.deleteSession(t.Context(), "ses_retirement"); err != nil {
						t.Fatalf("committed delete reported unexecuted: %v", err)
					}
					if _, err := f.stores.bundle.Sessions.Get(t.Context(), testsupport.MustSessionID("ses_retirement")); !errors.Is(err, session.ErrNotFound) {
						t.Fatalf("deleted Session = %v", err)
					}
				} else {
					view, err := f.restoreSession(t.Context(), portable)
					if err != nil {
						t.Fatalf("committed restore reported unexecuted: %v", err)
					}
					if view.Session.Title() != "replacement" {
						t.Fatalf("restore result = %+v", view)
					}
				}
				pending, found, err := f.stores.bundle.ResourceRetirements.Lookup(t.Context(), testsupport.MustSessionID("ses_retirement"))
				if err != nil || !found {
					t.Fatalf("committed responsibility = %v, %v", found, err)
				}
				wrong, err := sessions.NewDeletePlan(testsupport.MustSessionID("ses_retirement"))
				if err != nil {
					t.Fatal(err)
				}
				if err := f.stores.bundle.ResourceRetirements.Complete(t.Context(), wrong.Retirement()); err != nil {
					t.Fatal(err)
				}
				if actual, found, err := f.stores.bundle.ResourceRetirements.Lookup(t.Context(), testsupport.MustSessionID("ses_retirement")); err != nil || !found || actual != pending {
					t.Fatalf("wrong generation cleared responsibility: %+v, %v, %v", actual, found, err)
				}
				if release, ok, err := f.gate.AcquireSession(t.Context(), testsupport.MustSessionID("ses_retirement")); ok || !errors.Is(err, refusal) {
					if release != nil {
						release()
					}
					t.Fatalf("Session admission did not retain the cleanup failure: %t, %v", ok, err)
				}
				if admission, ok, err := f.gate.AcquireRun(t.Context(), testsupport.MustSessionID("ses_retirement"), f.workspace); ok || !errors.Is(err, refusal) {
					admission.Discard()
					t.Fatalf("Run admission did not retain the cleanup failure: %t, %v", ok, err)
				}
				if err := f.stores.bundle.Runs.Admit(t.Context(), run.Draft{
					SessionID: testsupport.MustSessionID("ses_retirement"), RunID: testsupport.MustRunID("run_new"), SegmentID: testsupport.MustSegmentID("seg_new"),
					ModelSelection: f.coordinator.DefaultModelSelection(), CreatedAt: time.Now().UTC(),
				}); !errors.Is(err, run.ErrSessionBusy) {
					t.Fatalf("durable admission crossed pending cleanup: %v", err)
				}
				if _, err := f.restoreSession(t.Context(), portable); !errors.Is(err, run.ErrSessionBusy) {
					t.Fatalf("replacement crossed pending cleanup: %v", err)
				}
				if err := f.retirer.RecoverPending(t.Context(), f.gate); err != nil {
					t.Fatalf("one Session's cleanup failure stopped recovery: %v", err)
				}
				if _, found, err := f.stores.bundle.ResourceRetirements.Lookup(t.Context(), testsupport.MustSessionID("ses_retirement")); err != nil || !found {
					t.Fatalf("failed cleanup released its fence: %v, %v", found, err)
				}
				f.resources.dropErr, f.resources.discardErr = nil, nil
				if release, ok, err := f.gate.AcquireSession(t.Context(), testsupport.MustSessionID("ses_retirement")); err != nil || !ok {
					t.Fatalf("recovered cleanup still fences the Session: %t, %v", ok, err)
				} else {
					release()
				}
				if _, found, err := f.stores.bundle.ResourceRetirements.Lookup(t.Context(), testsupport.MustSessionID("ses_retirement")); err != nil || found {
					t.Fatalf("completed responsibility = %v, %v", found, err)
				}
				if _, err := f.resources.Review(t.Context(), testsupport.MustSessionID("ses_retirement"), f.workspace, testsupport.MustRunID("run_boundary")); !errors.Is(err, sessions.ErrCheckpointUnavailable) {
					t.Fatalf("old checkpoint survived retirement: %v", err)
				}
			})
		}
	}
}

func TestCommittedResourceRetirementCrashRecovery(t *testing.T) {
	if cut := os.Getenv("FLAME_RETIREMENT_CRASH_CUT"); cut != "" {
		f := openRetirementFixture(t, os.Getenv("FLAME_RETIREMENT_CRASH_ROOT"), cut)
		f.seed(t)
		scratch, err := f.resources.isolator.Workspace(t.Context(), testsupport.MustSessionID("ses_retirement"), f.workspace)
		if errors.Is(err, sandbox.ErrUnavailable) {
			os.Exit(78)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.root, "scratch-path"), []byte(scratch), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := f.deleteSession(t.Context(), "ses_retirement"); err != nil {
			t.Fatal(err)
		}
		t.Fatal("crash cut was not reached")
	}
	for _, cut := range []string{"commit", "checkpoints", "sandbox", "completion"} {
		t.Run(cut, func(t *testing.T) {
			root := t.TempDir()
			output, err := runCrashHelper(t, "TestCommittedResourceRetirementCrashRecovery", "FLAME_RETIREMENT_CRASH_CUT="+cut, "FLAME_RETIREMENT_CRASH_ROOT="+root)
			var exited *exec.ExitError
			if errors.As(err, &exited) && exited.ExitCode() == 78 {
				t.Skip("host has no sandbox backend")
			}
			if !errors.As(err, &exited) || exited.ExitCode() != 77 {
				t.Fatalf("crash cut %s: %v\n%s", cut, err, output)
			}
			stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: filepath.Join(root, "data"), ValidateDirectory: persistencefixture.UnleasedDirectory})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := stores.Close(); err != nil {
					t.Error(err)
				}
			})
			if _, err := stores.Sessions.Get(t.Context(), testsupport.MustSessionID("ses_retirement")); !errors.Is(err, session.ErrNotFound) {
				t.Fatalf("history was not committed before crash: %v", err)
			}
			if _, pending, err := stores.ResourceRetirements.Lookup(t.Context(), testsupport.MustSessionID("ses_retirement")); err != nil || !pending {
				t.Fatalf("crash lost responsibility: %t, %v", pending, err)
			}
			buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, newReplyStub("recovered")), filepath.Join(root, "project"))
			if _, pending, err := stores.ResourceRetirements.Lookup(t.Context(), testsupport.MustSessionID("ses_retirement")); err != nil || pending {
				t.Fatalf("startup retained responsibility: %t, %v", pending, err)
			}
			checkpoints, err := workspaceadapter.OpenCheckpoints(t.Context(), filepath.Join(stores.DataDirectory, "checkpoints"), retirementGit(t))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := checkpoints.Review(t.Context(), testsupport.MustSessionID("ses_retirement"), filepath.Join(root, "project"), testsupport.MustRunID("run_boundary")); !errors.Is(err, sessions.ErrCheckpointUnavailable) {
				t.Fatalf("old checkpoint survived startup: %v", err)
			}
			scratch, err := os.ReadFile(filepath.Join(root, "scratch-path"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(string(scratch)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("old scratch survived restart: %v", err)
			}
			if body, err := os.ReadFile(filepath.Join(root, "project", "material.txt")); err != nil || string(body) != "boundary\n" {
				t.Fatalf("cleanup changed source workspace: %q, %v", body, err)
			}
		})
	}
}

type acceptedModelSelections struct{}

func (acceptedModelSelections) AdmitSelection(context.Context, flamemodel.Selection) error {
	return nil
}

func retirementGit(t *testing.T) git.Workspace {
	t.Helper()
	executable, err := gitprocess.Resolve(t.Context(), "git", os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	return git.Workspace{Command: executable}
}
