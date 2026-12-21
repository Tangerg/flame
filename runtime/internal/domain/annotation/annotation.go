package annotation

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type Subject struct {
	HistoryID string
	Digest    string
	SessionID identity.SessionID
	RunID     identity.RunID
	ItemID    identity.ItemID
}

// Author identifies who submitted the observation. The selected provider
// interprets its payload and can be a different contribution entirely.
type Author struct {
	ContextDigest string                      `json:"contextDigest,omitempty"`
	ID            string                      `json:"id"`
	Component     *extension.AnnotationSource `json:"component,omitzero"`
}

type Entry struct {
	CommandID    string
	Author       Author
	Position     framevalue.JSON
	SupersedesID string
	Source       extension.AnnotationSource
	Subject      Subject
	Content      framevalue.JSON
	CreatedAt    time.Time
}

var ErrConflict = errors.New("annotation: command already produced another observation")

func (e Entry) Validate() error {
	if e.CommandID == "" || e.Author.ID == "" || e.SupersedesID == e.CommandID || e.Subject.HistoryID == "" || e.CreatedAt.IsZero() {
		return errors.New("annotation: evidence is incomplete")
	}
	if component := e.Author.Component; component != nil {
		if err := component.Validate(); err != nil {
			return err
		}
		if _, err := framevalue.ParseDigest(e.Author.ContextDigest); err != nil {
			return err
		}
		if e.Author.ID != component.Contribution {
			return errors.New("annotation: author does not identify the component")
		}
	}
	if err := e.Source.Validate(); err != nil {
		return err
	}
	if _, err := framevalue.ParseDigest(e.Subject.Digest); err != nil {
		return err
	}
	return errors.Join(e.Subject.SessionID.Validate(), e.Subject.RunID.Validate(), e.Subject.ItemID.Validate(), e.Position.Validate(), e.Content.Validate(), instant.Validate(e.CreatedAt))
}
