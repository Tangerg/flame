package coordination

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/samber/lo"
)

var ErrWorkspaceUnavailable = errkind.New("memory: workspace is unavailable")
var ErrInvalidInput = errkind.New("memory: invalid input")

type Store interface {
	Get(ctx context.Context, id agentmemory.ItemID) (agentmemory.Item, bool, error)
	ByContent(ctx context.Context, project, content string) (agentmemory.Item, bool, error)
	AtCapacity(ctx context.Context, project string) (bool, error)
	ListPage(ctx context.Context, project, cursor string, limit pagination.RequestedLimit) (pagination.Page[agentmemory.Item], error)
	Insert(ctx context.Context, item agentmemory.Item) error
	Replace(ctx context.Context, item agentmemory.Item, previousRevision uint64) error
	Delete(ctx context.Context, item agentmemory.Item) error
}

type Coordinator struct {
	store Store
}

func New(store Store) (*Coordinator, error) {
	if lo.IsNil(store) {
		return nil, errors.New("memory: review store is required")
	}
	return &Coordinator{store: store}, nil
}

func NewItemID() agentmemory.ItemID {
	var entropy [agentmemory.ItemIDEntropyBytes]byte
	rand.Read(entropy[:])
	return agentmemory.NewItemID(entropy)
}

// The SDK prepares a reply in a read snapshot and commits Apply with that
// reply in the same transaction. No write is needed for an unchanged item.
type Mutation struct {
	Item  agentmemory.Item
	Apply func(context.Context) error
}

func (c *Coordinator) Item(ctx context.Context, id agentmemory.ItemID) (agentmemory.Item, error) {
	item, found, err := c.store.Get(ctx, id)
	if err != nil {
		return agentmemory.Item{}, err
	}
	if !found {
		return agentmemory.Item{}, agentmemory.ErrNotFound
	}
	return item, nil
}

func (c *Coordinator) ToolItem(ctx context.Context, scope agentmemory.Scope, location Location, id agentmemory.ItemID) (agentmemory.Item, error) {
	project, err := location.target(scope)
	if err != nil {
		return agentmemory.Item{}, err
	}
	item, err := c.Item(ctx, id)
	if err != nil {
		return agentmemory.Item{}, err
	}
	if item.Project() != project || !item.Visible() {
		return agentmemory.Item{}, agentmemory.ErrNotFound
	}
	return item, nil
}

func (c *Coordinator) PrepareAdd(ctx context.Context, scope agentmemory.Scope, location Location, content string) (Mutation, error) {
	project, err := location.target(scope)
	if err != nil {
		return Mutation{}, err
	}
	parsed, err := agentmemory.ParseContent(content)
	if err != nil {
		return Mutation{}, ErrInvalidInput.Wrap(err)
	}
	current, found, err := c.store.ByContent(ctx, project, parsed.String())
	if err != nil {
		return Mutation{}, err
	}
	if !found || !current.Visible() {
		full, err := c.store.AtCapacity(ctx, project)
		if err != nil {
			return Mutation{}, err
		}
		if full {
			return Mutation{}, agentmemory.ErrTargetFull
		}
	}
	if found {
		item, err := current.ActivateFromUser(time.Now())
		if err != nil {
			return Mutation{}, err
		}
		return c.replace(current, item), nil
	}
	item, err := agentmemory.NewUserItem(NewItemID(), project, parsed, time.Now())
	if err != nil {
		return Mutation{}, err
	}
	return Mutation{Item: item, Apply: func(ctx context.Context) error { return c.store.Insert(ctx, item) }}, nil
}

func (c *Coordinator) PrepareUpdate(ctx context.Context, current agentmemory.Item, expectedRevision uint64, content *string, pinned *bool) (Mutation, error) {
	var parsed *agentmemory.Content
	if content != nil {
		value, err := agentmemory.ParseContent(*content)
		if err != nil {
			return Mutation{}, ErrInvalidInput.Wrap(err)
		}
		parsed = &value
	}
	item, err := current.Edit(expectedRevision, parsed, pinned, time.Now())
	if err != nil {
		return Mutation{}, err
	}
	if item.Content() != current.Content() {
		_, found, err := c.store.ByContent(ctx, current.Project(), item.Content())
		if err != nil {
			return Mutation{}, err
		}
		if found {
			return Mutation{}, agentmemory.ErrDuplicateContent
		}
	}
	return c.replace(current, item), nil
}

func (c *Coordinator) PrepareReview(current agentmemory.Item, expectedRevision uint64, decision agentmemory.ReviewDecision) (Mutation, error) {
	item, err := current.Review(expectedRevision, decision, time.Now())
	if err != nil {
		return Mutation{}, err
	}
	return c.replace(current, item), nil
}

func (c *Coordinator) PrepareDelete(current agentmemory.Item, expectedRevision uint64) (Mutation, error) {
	if err := current.CheckEditable(expectedRevision); err != nil {
		return Mutation{}, err
	}
	return Mutation{Item: current, Apply: func(ctx context.Context) error { return c.store.Delete(ctx, current) }}, nil
}

func (c *Coordinator) replace(current, item agentmemory.Item) Mutation {
	revision := current.Revision()
	if item.Revision() == revision {
		return Mutation{Item: current}
	}
	return Mutation{Item: item, Apply: func(ctx context.Context) error { return c.store.Replace(ctx, item, revision) }}
}

// Location is where a caller works: its Flame Project when its Session has one,
// otherwise its workspace directory.
type Location struct {
	CWD     string
	Project string
}

func (l Location) target(scope agentmemory.Scope) (string, error) {
	if err := scope.Validate(); err != nil {
		return "", ErrInvalidInput.Wrap(err)
	}
	if scope == agentmemory.ScopeUser {
		return "", nil
	}
	return l.ProjectTarget()
}

// ProjectTarget keys project-scoped memory by the Flame Project when present, so a
// directory's memories never reach a Project that happens to share it.
func (l Location) ProjectTarget() (string, error) {
	if l.Project != "" {
		if _, err := identity.ParseProject(l.Project); err != nil {
			return "", ErrInvalidInput.Wrap(err)
		}
		return l.Project, nil
	}
	project, err := filesystem.CanonicalDirectory(l.CWD)
	if err != nil {
		return "", ErrWorkspaceUnavailable.Wrap(err)
	}
	return project, nil
}
