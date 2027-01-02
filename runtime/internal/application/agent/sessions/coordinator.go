package sessions

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/runtime/internal/keylock"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
)

type Store interface {
	CatalogVersion(context.Context) (int64, error)
	ListPage(ctx context.Context, read CatalogRead) ([]CatalogEntry, error)
	CatalogEntry(ctx context.Context, id identity.SessionID) (CatalogEntry, error)
	Get(ctx context.Context, id identity.SessionID) (session.Session, error)
	Insert(ctx context.Context, value session.Session) error
	Save(ctx context.Context, replacement session.Replacement) error
	SetDefaults(context.Context, identity.SessionID, session.Defaults) (session.Defaults, error)
	SetFavorite(context.Context, identity.SessionID, Preferences) (Preferences, error)
	CheckBinding(context.Context, identity.SessionID) error
	CheckHistory(context.Context, identity.SessionID, string) error
	SaveCatalogEntry(ctx context.Context, replacement session.Replacement, historyID string) (CatalogEntry, error)
}

type projectReader interface {
	Get(ctx context.Context, id identity.ProjectID) (project.Project, error)
}

type modelAdmitter interface {
	AdmitSelection(ctx context.Context, selection flamemodel.Selection, origin modelref.ChatOrigin) error
}

type planBoundaries interface {
	Boundary(ctx context.Context, runID identity.RunID) (plan.Document, bool, error)
}

type WriteSets interface {
	ApplyFork(ctx context.Context, fork ForkPlan) (CatalogEntry, error)
	ApplyRollback(ctx context.Context, rollback RollbackPlan) error
	ApplyRestore(ctx context.Context, restore RestorePlan) (Info, error)
	ApplyDelete(ctx context.Context, deletion DeletePlan) error
}

type sessionSnapshots interface {
	ReadExport(context.Context, identity.SessionID, string) (ExportSnapshot, error)
	CheckIdentities(context.Context, HistorySnapshot) error
	ReadHistoryReview(context.Context, HistorySelection) (HistoryReview, error)
	// ReadForkMaterial transfers an independent copy of the reviewed prefix.
	ReadForkMaterial(context.Context, ForkSpec) (ForkMaterial, error)
}

type MaterialReader interface {
	ReadInfo(context.Context, identity.SessionID) (Info, error)
	ReadInput(context.Context, identity.SessionID, string, identity.ItemID) (InputRecord, error)
	UnappliedInputs(context.Context, identity.SessionID, []identity.RunID) ([]InputRecord, error)
}

type transientState interface {
	QuiesceSession(sessionID identity.SessionID) error
	QuiesceWorkspace(root string) error
	ForgetSessionContext(sessionID identity.SessionID)
	ForgetWorkspace(root string)
}

type HistorySnapshot struct {
	InheritedThrough identity.RunID
	Inputs           []InputRecord
	Session          session.Session
	Messages         []chat.Message
	Items            []transcript.Item
	Runs             []HistoryRun
	ToolResults      []transcript.ToolResultBlob
}

type Snapshot struct {
	Favorite bool
	HistorySnapshot
	Plan plan.Document
}

type WorkspaceCheckpoints interface {
	Review(ctx context.Context, sessionID identity.SessionID, root session.Workspace, runID identity.RunID) (CheckpointEvidence, error)
	Restore(ctx context.Context, sessionID identity.SessionID, root session.Workspace, runID identity.RunID, approved CheckpointEvidence) error
}

type sandboxDiscarder interface {
	Discard(sessionID identity.SessionID) error
}

// afterCommit runs exactly once after commit succeeds; settlement after a
// successful commit is recorded rather than returned so a committed mutation is
// never reported as failed.
type goalMutationGuard interface {
	WithSessionMutation(
		ctx context.Context,
		sessionIDs []identity.SessionID,
		commit func(context.Context) error,
		afterCommit func(context.Context) error,
	) error
}

type workspaceMutations interface {
	SessionPending(context.Context, identity.SessionID) (bool, error)
	SaveOperation(context.Context, Maintenance) error
	Operation(context.Context, identity.SessionID, string) (Maintenance, error)
	Record(ctx context.Context, m WorkspaceMutation) error
	Complete(ctx context.Context, m WorkspaceMutation, write func(context.Context) ([]byte, error)) error
	ListPending(ctx context.Context) ([]WorkspaceMutation, error)
}

type resourceRetirements interface {
	Lookup(context.Context, identity.SessionID) (ResourceRetirement, bool, error)
	ListPendingSessions(context.Context) ([]identity.SessionID, error)
	Complete(context.Context, ResourceRetirement) error
}

type Coordinator struct {
	sessions              Store
	transcript            transcriptItems
	runs                  runReader
	plan                  PlanServices
	snapshots             sessionSnapshots
	material              MaterialReader
	writes                WriteSets
	transientState        transientState
	paths                 workspaceResolver
	projects              projectReader
	models                modelAdmitter
	defaultModelSelection flamemodel.Selection
	checkpoints           WorkspaceCheckpoints
	sandbox               sandboxDiscarder
	goals                 goalMutationGuard
	mutations             workspaceMutations
	rollbacks             rollbackClaims
	retirer               *ResourceRetirer
	admissions            *ownership.Gate
	titles                titleClaims
	// Notices are published post-commit: a signal for a rolled-back transaction would
	// send listeners to re-read unchanged state.
	invalidations    invalidation.Publish
	rollbackReceipts RollbackReceiptEncoder
	now              func() time.Time
	newID            func() identity.SessionID
}

type Dependencies struct {
	Sessions              Store
	Transcript            transcriptItems
	Runs                  runReader
	Plan                  PlanServices
	Snapshots             sessionSnapshots
	Material              MaterialReader
	Writes                WriteSets
	TransientState        transientState
	Paths                 workspaceResolver
	Projects              projectReader
	Models                modelAdmitter
	DefaultModelSelection flamemodel.Selection
	Checkpoints           WorkspaceCheckpoints
	Sandbox               sandboxDiscarder
	Goals                 goalMutationGuard
	Mutations             workspaceMutations
	Retirer               *ResourceRetirer
	Admissions            *ownership.Gate
	Invalidations         invalidation.Publish
	RollbackReceipts      RollbackReceiptEncoder
	Now                   func() time.Time
	NewID                 func() identity.SessionID
}

func New(deps Dependencies) (*Coordinator, error) {
	if err := dependency.Require("sessions", dependency.Set{
		"session store":            deps.Sessions,
		"transcript":               deps.Transcript,
		"plan boundary reader":     deps.Plan.Boundaries,
		"plan replacements":        deps.Plan.Replacements,
		"goal mutation guard":      deps.Goals,
		"workspace mutations":      deps.Mutations,
		"session resource retirer": deps.Retirer,
		"run store":                deps.Runs,
		"snapshot reader":          deps.Snapshots,
		"session views":            deps.Material,
		"write sets":               deps.Writes,
		"session transient state":  deps.TransientState,
		"workspace resolver":       deps.Paths,
		"project reader":           deps.Projects,
		"model admitter":           deps.Models,
		"admissions":               deps.Admissions,
		"workspace checkpoints":    deps.Checkpoints,
		"sandbox discarder":        deps.Sandbox,
		"clock":                    deps.Now,
		"session id generator":     deps.NewID,
		"invalidations":            deps.Invalidations,
		"rollback receipt encoder": deps.RollbackReceipts,
	}); err != nil {
		return nil, err
	}
	if err := deps.DefaultModelSelection.ValidateExact(); err != nil {
		return nil, fmt.Errorf("sessions: default model selection: %w", err)
	}
	return &Coordinator{
		sessions:              deps.Sessions,
		transcript:            deps.Transcript,
		runs:                  deps.Runs,
		plan:                  deps.Plan,
		snapshots:             deps.Snapshots,
		material:              deps.Material,
		writes:                deps.Writes,
		transientState:        deps.TransientState,
		paths:                 deps.Paths,
		projects:              deps.Projects,
		models:                deps.Models,
		defaultModelSelection: deps.DefaultModelSelection,
		checkpoints:           deps.Checkpoints,
		sandbox:               deps.Sandbox,
		goals:                 deps.Goals,
		mutations:             deps.Mutations,
		rollbacks:             rollbackClaims{pending: make(map[WorkspaceRollbackReceipt]claimedRollback)},
		retirer:               deps.Retirer,
		admissions:            deps.Admissions,
		titles:                titleClaims{writes: keylock.NewSet()},
		invalidations:         deps.Invalidations,
		rollbackReceipts:      deps.RollbackReceipts,
		now:                   deps.Now,
		newID:                 deps.NewID,
	}, nil
}
