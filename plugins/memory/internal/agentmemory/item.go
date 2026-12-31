package agentmemory

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
)

type Item struct {
	id        ItemID
	revision  exactint.Counter
	scope     Scope
	project   string
	content   string
	origin    Origin
	status    Status
	pinned    bool
	sessionID identity.SessionID
	day       string
	createdAt time.Time
	updatedAt time.Time
}

type ItemSnapshot struct {
	ID        ItemID
	Revision  uint64
	Scope     Scope
	Project   string
	Content   string
	Origin    Origin
	Status    Status
	Pinned    bool
	SessionID identity.SessionID
	Day       string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func RestoreItem(snapshot ItemSnapshot) (Item, error) {
	revision, err := exactint.Restore(snapshot.Revision)
	if err != nil || revision.IsZero() {
		return Item{}, errInvalidRevision
	}
	item := Item{
		id: snapshot.ID, revision: revision, scope: snapshot.Scope, project: snapshot.Project, content: snapshot.Content,
		origin: snapshot.Origin, status: snapshot.Status, pinned: snapshot.Pinned,
		sessionID: snapshot.SessionID, day: snapshot.Day,
		createdAt: snapshot.CreatedAt.UTC(), updatedAt: snapshot.UpdatedAt.UTC(),
	}
	if err := item.validate(); err != nil {
		return Item{}, err
	}
	return item, nil
}

func (i Item) ID() ItemID                    { return i.id }
func (i Item) Revision() uint64              { return i.revision.Value() }
func (i Item) Scope() Scope                  { return i.scope }
func (i Item) Project() string               { return i.project }
func (i Item) Content() string               { return i.content }
func (i Item) Origin() Origin                { return i.origin }
func (i Item) Status() Status                { return i.status }
func (i Item) Pinned() bool                  { return i.pinned }
func (i Item) SessionID() identity.SessionID { return i.sessionID }
func (i Item) Day() string                   { return i.day }
func (i Item) CreatedAt() time.Time          { return i.createdAt }
func (i Item) UpdatedAt() time.Time          { return i.updatedAt }

func NewProposal(id ItemID, project string, content Content, now time.Time) (Item, error) {
	return newItem(id, ScopeProject, project, content, OriginAuto, StatusPending, now)
}

func NewUserItem(id ItemID, scope Scope, project string, content Content, now time.Time) (Item, error) {
	return newItem(id, scope, project, content, OriginUser, StatusActive, now)
}

func (i Item) ActivateFromUser(content Content, now time.Time) (Item, error) {
	if i.status == StatusActive {
		return Item{}, errors.New("agentmemory: active item cannot be activated again")
	}
	now = now.UTC()
	if now.IsZero() || now.Before(i.updatedAt) {
		return Item{}, errors.New("agentmemory: activation time precedes current item")
	}
	if err := instant.Validate(now); err != nil {
		return Item{}, fmt.Errorf("agentmemory: activation time: %w", err)
	}
	revision, err := i.revision.Next()
	if err != nil {
		return Item{}, err
	}
	i.revision = revision
	i = i.withUserContent(content.text, now)
	i.pinned = false
	i.updatedAt = now
	return i, nil
}

func (i Item) Edit(expectedRevision uint64, content *Content, pinned *bool, now time.Time) (Item, error) {
	if err := i.CheckRevision(expectedRevision); err != nil {
		return Item{}, err
	}
	if err := i.ValidateVisible(); err != nil {
		return Item{}, err
	}
	canonicalContent := i.content
	if content != nil {
		canonicalContent = content.text
	}
	contentChanged := canonicalContent != i.content
	pinChanged := pinned != nil && i.pinned != *pinned
	if !contentChanged && !pinChanged {
		return i, nil
	}
	now = now.UTC()
	if now.IsZero() || now.Before(i.updatedAt) {
		return Item{}, errors.New("agentmemory: edit time precedes current item")
	}
	if err := instant.Validate(now); err != nil {
		return Item{}, fmt.Errorf("agentmemory: edit time: %w", err)
	}
	revision, err := i.revision.Next()
	if err != nil {
		return Item{}, err
	}
	i.revision = revision
	if contentChanged {
		i = i.withUserContent(canonicalContent, now)
	}
	if pinChanged {
		i.pinned = *pinned
	}
	i.updatedAt = now
	return i, nil
}

func (i Item) withUserContent(content string, now time.Time) Item {
	i.content = content
	i.origin = OriginUser
	i.status = StatusActive
	i.sessionID = identity.SessionID{}
	i.day = now.Format(time.DateOnly)
	return i
}

func (i Item) Review(expectedRevision uint64, decision ReviewDecision, now time.Time) (Item, error) {
	if err := i.CheckRevision(expectedRevision); err != nil {
		return Item{}, err
	}
	status, err := decision.Result()
	if err != nil {
		return Item{}, err
	}
	if i.status != StatusPending {
		return Item{}, fmt.Errorf("%w: item %q is %s", ErrNotPending, i.id, i.status)
	}
	now = now.UTC()
	if now.IsZero() || now.Before(i.updatedAt) {
		return Item{}, errors.New("agentmemory: review time precedes current item")
	}
	if err := instant.Validate(now); err != nil {
		return Item{}, fmt.Errorf("agentmemory: review time: %w", err)
	}
	i.revision, err = i.revision.Next()
	if err != nil {
		return Item{}, err
	}
	i.status = status
	i.updatedAt = now
	return i, nil
}

func (i Item) ValidateVisible() error {
	if i.status == StatusRejected {
		return ErrNotVisible
	}
	return nil
}

func (i Item) CheckRevision(expected uint64) error {
	if expected == 0 || expected > exactint.Maximum {
		return errInvalidRevision
	}
	if expected != i.revision.Value() {
		return ErrRevisionConflict
	}
	return nil
}

func (i Item) ValidateRemoval(expectedRevision uint64) error {
	if err := i.CheckRevision(expectedRevision); err != nil {
		return err
	}
	return i.ValidateVisible()
}

func newItem(id ItemID, scope Scope, project string, content Content, origin Origin, status Status, now time.Time) (Item, error) {
	now = now.UTC()
	item := Item{
		id: id, revision: exactint.First(), scope: scope, project: project, content: content.text, origin: origin, status: status,
		day: now.Format(time.DateOnly), createdAt: now, updatedAt: now,
	}
	if err := item.validate(); err != nil {
		return Item{}, err
	}
	return item, nil
}

func (i Item) validate() error {
	if err := i.id.validate(); err != nil {
		return err
	}
	if err := ValidateTarget(i.scope, i.project); err != nil {
		return err
	}
	content, err := normalizeContent(i.content)
	if err != nil {
		return fmt.Errorf("agentmemory: item %w", err)
	}
	if content != i.content {
		return errors.New("agentmemory: item content is not canonical")
	}
	if err := errors.Join(i.origin.validate(), i.status.validate()); err != nil {
		return err
	}
	if i.origin == OriginUser && i.status != StatusActive {
		return errors.New("agentmemory: user-authored item must be active")
	}
	return i.validateTimestamps()
}

func (i Item) validateTimestamps() error {
	if i.createdAt.IsZero() || i.updatedAt.IsZero() {
		return errors.New("agentmemory: item timestamps are required")
	}
	if err := instant.Validate(i.createdAt, i.updatedAt); err != nil {
		return fmt.Errorf("agentmemory: item timestamps: %w", err)
	}
	if i.updatedAt.Before(i.createdAt) {
		return errors.New("agentmemory: item update precedes creation")
	}
	return nil
}
