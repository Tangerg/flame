package conversation

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type Session struct {
	protocol.SessionInfo
	Workspace workspace.Workspace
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

func (s Session) DefaultModel() protocol.SessionModel {
	if s.Defaults.Model == nil {
		return protocol.SessionModel{}
	}
	return *s.Defaults.Model
}

func (s Session) LastEnding() runoutcome.Kind {
	if s.LastRootOutcome == nil {
		return ""
	}
	return s.LastRootOutcome.Kind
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

func (s SessionQuery) Normalize() (SessionQuery, error) {
	if !utf8.ValidString(s.Search) {
		return SessionQuery{}, errors.New("session query: search is not valid UTF-8")
	}
	s.Search = strings.TrimSpace(s.Search)
	if strings.ContainsRune(s.Search, 0) {
		return SessionQuery{}, errors.New("session query: search contains NUL")
	}
	if err := protocol.ValidateWireTree(protocol.ListSessionsRequest{PageQuery: protocol.PageQuery{Cursor: s.Cursor}, Search: s.Search, IDPrefix: s.IDPrefix, Activity: s.Status}); err != nil {
		return SessionQuery{}, fmt.Errorf("session query: %w", err)
	}
	return s, nil
}

type SessionPage struct {
	Items      []Session
	NextCursor string
}

type UpdateSession struct {
	SessionID string
	Title     *string
	Workspace *string
	Version   string
}

func (u UpdateSession) Validate() error {
	if err := protocol.ValidateSessionID(u.SessionID); err != nil {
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
		return fmt.Errorf("session update requires a version")
	}
	return nil
}

type ForkSession struct {
	SessionID string `json:"sessionId"`
	FromRunID string `json:"fromRunId,omitzero"`
	Title     string `json:"title,omitzero"`
}

func (f ForkSession) Validate() error {
	if err := protocol.ValidateSessionID(f.SessionID); err != nil {
		return fmt.Errorf("session fork: %w", err)
	}
	if f.FromRunID != "" {
		if err := protocol.ValidateRunID(f.FromRunID); err != nil {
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

func (s Session) Deletion() DeleteSession {
	return DeleteSession{SessionID: s.ID, HistoryID: s.HistoryID, Version: s.Version, LatestRootID: s.LastRootID}
}

func (d DeleteSession) Validate() error {
	if err := protocol.ValidateSessionID(d.SessionID); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	if d.Version == "" || d.HistoryID == "" {
		return errors.New("delete session: missing reviewed version or history")
	}
	return nil
}
