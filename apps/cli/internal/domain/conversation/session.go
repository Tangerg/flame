package conversation

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type Card struct {
	protocol.SessionCard
	Workspace workspace.Binding
}

type Session struct {
	Card
	Current protocol.Current
}

func SessionOf(info protocol.SessionInfo) Session {
	return Session{Card: Card{SessionCard: info.SessionCard}, Current: info.Current}
}

func (s Session) Held() bool {
	return s.Current.Start.Reason == string(protocol.ErrEffectUnresolved)
}

// StartTarget binds an input to the same history and conditions that the sender saw.
func (s Session) StartTarget() (protocol.StartTarget, error) {
	action := s.Current.Start
	if !action.Allowed() {
		if s.ActiveRootID != "" {
			return protocol.StartTarget{}, ErrSessionBusy
		}
		if s.Held() {
			return protocol.StartTarget{}, ErrSessionHeld
		}
		return protocol.StartTarget{}, fmt.Errorf("start refused: %s", action.Reason)
	}
	return protocol.StartTarget{Kind: protocol.StartExisting, SessionID: s.ID, HistoryID: s.HistoryID, Condition: action.Condition}, nil
}

func (c Card) DefaultModel() protocol.SessionModel {
	if c.Defaults.Model == nil {
		return protocol.SessionModel{}
	}
	return *c.Defaults.Model
}

func (c Card) LastEnding() runoutcome.Kind {
	if c.LastRoot == nil || c.LastRoot.Inherited {
		return ""
	}
	return c.LastRoot.Outcome.Kind
}

type ModelRef struct {
	Provider string
	Model    string
}

const modelRefSeparator = "/"

func newModelRef(provider, model string) (ModelRef, error) {
	ref := ModelRef{Provider: provider, Model: model}
	if err := ref.Validate(); err != nil {
		return ModelRef{}, err
	}
	return ref, nil
}

func ParseModelRef(value string) (ModelRef, error) {
	provider, model, found := strings.Cut(value, modelRefSeparator)
	if !found {
		return ModelRef{}, fmt.Errorf("model identity must use provider%smodel form", modelRefSeparator)
	}
	return newModelRef(provider, model)
}

func (m ModelRef) Validate() error {
	if err := flamemodel.ValidateSelection(m.Provider, m.Model, ""); err != nil {
		return err
	}
	if strings.Contains(m.Provider, modelRefSeparator) {
		return fmt.Errorf("model identity provider must not contain %q", modelRefSeparator)
	}
	return nil
}

type SessionQuery struct {
	Cursor    string
	PageSize  PageSize
	Search    string
	IDPrefix  string
	Workspace string
	Status    protocol.SessionStatus
}

type SessionPage struct {
	Items      []Card
	NextCursor string
}

type UpdateSession struct {
	SessionID string
	Title     *string
	Workspace *string
	Version   string
}

func (u UpdateSession) Validate() error {
	if err := identity.ValidateSession(u.SessionID); err != nil {
		return fmt.Errorf("session update: %w", err)
	}
	if u.Title == nil && u.Workspace == nil {
		return errors.New("session update: no fields are selected")
	}
	if u.Title != nil && strings.TrimSpace(*u.Title) == "" {
		return errors.New("session update: title is empty")
	}
	if u.Workspace != nil && strings.TrimSpace(*u.Workspace) == "" {
		return errors.New("session update: workspace is empty")
	}
	if u.Version == "" {
		return errors.New("session update requires a version")
	}
	return nil
}

type ForkSession struct {
	SessionID string `json:"sessionId"`
	FromRunID string `json:"fromRunId,omitzero"`
	Title     string `json:"title,omitzero"`
}

func (f ForkSession) Validate() error {
	if err := identity.ValidateSession(f.SessionID); err != nil {
		return fmt.Errorf("session fork: %w", err)
	}
	if f.FromRunID != "" {
		if err := identity.ValidateRun(f.FromRunID); err != nil {
			return fmt.Errorf("session fork: %w", err)
		}
	}
	if f.Title != "" && strings.TrimSpace(f.Title) == "" {
		return errors.New("session fork: title is empty")
	}
	return nil
}

type DeleteSession struct {
	SessionID    string
	HistoryID    string
	Version      string
	LatestRootID string
}

func (c Card) Deletion() DeleteSession {
	return DeleteSession{SessionID: c.ID, HistoryID: c.HistoryID, Version: c.Version, LatestRootID: c.LastRootID()}
}

func (d DeleteSession) Validate() error {
	if err := identity.ValidateSession(d.SessionID); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	if d.Version == "" || d.HistoryID == "" {
		return errors.New("delete session: missing reviewed version or history")
	}
	return nil
}
