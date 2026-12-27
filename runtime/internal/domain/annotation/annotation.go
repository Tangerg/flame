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

type Entry struct {
	CommandID string
	// The local owner submits an observation without a component. The provider
	// that interprets it can be a different contribution entirely.
	Component    *extension.AnnotationSource
	Position     framevalue.JSON
	SupersedesID string
	Source       extension.AnnotationSource
	Subject      Subject
	Content      framevalue.JSON
	CreatedAt    time.Time
}

var ErrConflict = errors.New("annotation: feedback changed")

func (e Entry) Validate() error {
	if e.CommandID == "" || e.SupersedesID == e.CommandID || e.Subject.HistoryID == "" || e.CreatedAt.IsZero() {
		return errors.New("annotation: evidence is incomplete")
	}
	if e.Component != nil {
		if err := e.Component.Validate(); err != nil {
			return err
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

// Supersedes reports whether e is its author's later view of the same evidence
// through the same provider.
func (e Entry) Supersedes(previous Entry) bool {
	return e.SupersedesID == previous.CommandID && e.SameSubjectAndParties(previous)
}

func (e Entry) SameSubjectAndParties(other Entry) bool {
	return e.Subject == other.Subject && sameParty(&e.Source, &other.Source) && sameParty(e.Component, other.Component)
}

// Every release of an installed contribution speaks for the same party.
func sameParty(a, b *extension.AnnotationSource) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.InstallationID == b.InstallationID && a.Contribution == b.Contribution
}
