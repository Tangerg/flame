package sessions

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type workspaceResolver interface {
	Bind(path string) (session.Workspace, error)
	Inspect(path string) (workspace.DirectoryInspection, error)
}

type Patch struct {
	Title     *string
	Workspace *session.Workspace
	Project   *identity.ProjectID
	Isolated  *bool
	Version   string
}

// A Run reads the Project with the workspace whenever a Segment opens, so
// both change only while no Run can observe them.
func (p Patch) changesRunScope() bool {
	return p.Workspace != nil || p.Isolated != nil || p.Project != nil
}

func (p Patch) clone() Patch {
	if p.Title != nil {
		p.Title = new(*p.Title)
	}
	if p.Workspace != nil {
		p.Workspace = new(*p.Workspace)
	}
	if p.Project != nil {
		p.Project = new(*p.Project)
	}
	if p.Isolated != nil {
		p.Isolated = new(*p.Isolated)
	}
	return p
}

func (c *Coordinator) Get(ctx context.Context, id identity.SessionID) (session.Session, error) {
	return c.sessions.Get(ctx, id)
}

func (c *Coordinator) RequireWorkspace(bound session.Workspace) error {
	if bound.Empty() {
		return session.ErrBindingInvalid
	}
	observed, err := c.paths.Bind(bound.Path())
	if err != nil {
		return err
	}
	if observed != bound {
		return workspace.ErrCWDReplaced
	}
	return nil
}

func (c *Coordinator) Create(ctx context.Context, draft session.Draft, complete operation.Reply[Info]) error {
	release, err := c.claimWorkspace(draft.Workspace)
	if err != nil {
		return err
	}
	defer release()
	created, err := c.PrepareOpening(ctx, draft)
	if err != nil {
		return err
	}
	if err := complete(ctx, func(ctx context.Context) (Info, error) {
		if err := c.sessions.Insert(ctx, created); err != nil {
			return Info{}, err
		}
		return c.Info(ctx, created.ID())
	}); err != nil {
		return err
	}
	c.publishSessionMoved(created.ID())
	return nil
}

func (c *Coordinator) DefaultModelSelection() flamemodel.Selection {
	return c.defaultModelSelection
}

func (c *Coordinator) PrepareOpening(ctx context.Context, draft session.Draft) (session.Session, error) {
	if err := c.requireProject(ctx, draft.Project); err != nil {
		return session.Session{}, err
	}
	if err := c.admitModel(ctx, draft.Selection); err != nil {
		return session.Session{}, err
	}
	draft.ID = c.newID()
	draft.CreatedAt = c.now()
	return session.New(draft)
}

func (c *Coordinator) CheckProjectWork(ctx context.Context, id identity.ProjectID) error {
	if id.IsZero() {
		return nil
	}
	current, err := c.projects.Get(ctx, id)
	if err != nil {
		return err
	}
	return current.CheckWork()
}

// Projects are never deleted, so an existence check before the write cannot be
// invalidated by the time the membership commits.
func (c *Coordinator) requireProject(ctx context.Context, id identity.ProjectID) error {
	if id.IsZero() {
		return nil
	}
	_, err := c.projects.Get(ctx, id)
	return err
}

func (c *Coordinator) admitModel(ctx context.Context, model flamemodel.Selection) error {
	if !model.Configured() {
		return nil
	}
	if err := c.models.AdmitSelection(ctx, model, modelref.DirectConversation); err != nil {
		return fmt.Errorf("sessions: model selection is not admitted: %w", err)
	}
	return nil
}

func (c *Coordinator) SetDefaults(ctx context.Context, id identity.SessionID, version string, model *flamemodel.Selection, limit *int64, complete operation.Reply[session.Defaults]) error {
	current, err := c.Get(ctx, id)
	if err != nil {
		return err
	}
	next, err := current.Defaults().Change(version, model, limit)
	if err != nil {
		return err
	}
	if model != nil {
		if err := c.admitModel(ctx, *model); err != nil {
			return err
		}
	}
	if err := complete(ctx, func(ctx context.Context) (session.Defaults, error) {
		return c.sessions.SetDefaults(ctx, id, next)
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.InSession(invalidation.Settings, id), invalidation.InSession(invalidation.Sessions, id))
	return nil
}

func (c *Coordinator) SetFavorite(ctx context.Context, id identity.SessionID, next Preferences, complete operation.Reply[Preferences]) error {
	if err := complete(ctx, func(ctx context.Context) (Preferences, error) {
		return c.sessions.SetFavorite(ctx, id, next)
	}); err != nil {
		return err
	}
	c.publishSessionMoved(id)
	return nil
}

func (c *Coordinator) Update(ctx context.Context, id identity.SessionID, patch Patch, complete operation.Reply[CatalogEntry]) error {
	patch = patch.clone()
	if patch.Workspace != nil && !patch.Workspace.Empty() {
		release, err := c.claimWorkspace(*patch.Workspace)
		if err != nil {
			return err
		}
		defer release()
	}
	if patch.Project != nil {
		if err := c.requireProject(ctx, *patch.Project); err != nil {
			return err
		}
	}
	if patch.changesRunScope() {
		releaseSession, err := c.ClaimIdleSession(ctx, id)
		if err != nil {
			return err
		}
		defer releaseSession()
	}
	entry, err := c.sessions.CatalogEntry(ctx, id)
	if err != nil {
		return err
	}
	if patch.Version != entry.Version() {
		return session.ErrRevisionConflict
	}
	current := entry.Session
	updated, changed, err := current.Apply(session.Patch{
		Title: patch.Title, Workspace: patch.Workspace, Project: patch.Project, Isolated: patch.Isolated,
	}, c.now())
	if err != nil {
		return err
	}
	if !changed {
		return complete(ctx, func(ctx context.Context) (CatalogEntry, error) {
			latest, err := c.sessions.CatalogEntry(ctx, id)
			if err == nil && latest.Version() != patch.Version {
				return CatalogEntry{}, session.ErrRevisionConflict
			}
			return latest, err
		})
	}
	replacement, err := session.NextReplacement(current, updated)
	if err != nil {
		return fmt.Errorf("sessions: prepare session replacement: %w", err)
	}
	if replacement.ChangesBinding() {
		if err := c.sessions.CheckBinding(ctx, id); err != nil {
			return err
		}
	}
	if !current.SharesExecutionPolicy(updated) {
		if err := c.retireExecutionPolicy(id); err != nil {
			return err
		}
	}
	if err := complete(ctx, func(ctx context.Context) (CatalogEntry, error) {
		return c.sessions.SaveCatalogEntry(ctx, replacement, entry.HistoryID)
	}); err != nil {
		return err
	}
	moved := invalidation.InSession(invalidation.Sessions, id)
	moved.Previous = invalidation.ScopeOf(current)
	c.invalidations.Notify(moved)
	return nil
}

// A committed execution-policy change must not inherit processes, context evidence
// or an isolated copy from the preceding policy, so those are retired before
// persistence exposes the replacement.
func (c *Coordinator) retireExecutionPolicy(id identity.SessionID) error {
	if err := c.transientState.QuiesceSession(id); err != nil {
		return fmt.Errorf("sessions: quiesce process-local session state before execution policy change: %w", err)
	}
	if err := c.sandbox.Discard(id); err != nil {
		return fmt.Errorf("sessions: discard sandbox copy before execution policy change: %w", err)
	}
	c.transientState.ForgetSessionContext(id)
	return nil
}

func (c *Coordinator) bindWorkspace(path string) (session.Workspace, func(), error) {
	release, acquired, err := c.admissions.AcquireWorkspaceBinding(path)
	if err != nil {
		return session.Workspace{}, nil, err
	}
	if !acquired {
		return session.Workspace{}, nil, fmt.Errorf("%w: %q is being released", workspace.ErrCWDUnavailable, path)
	}
	// Keep the checkout present from directory validation through the Session commit.
	bound, err := c.paths.Bind(path)
	if err != nil {
		release()
		return session.Workspace{}, nil, err
	}
	return bound, release, nil
}

func (c *Coordinator) claimWorkspace(bound session.Workspace) (func(), error) {
	current, release, err := c.bindWorkspace(bound.Path())
	if err != nil {
		return nil, err
	}
	if current != bound {
		release()
		return nil, workspace.ErrCWDReplaced
	}
	return release, nil
}
