package goal

import (
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type EndCause string

const (
	Fulfilled EndCause = "fulfilled"
	Revised   EndCause = "revised"
	Cleared   EndCause = "cleared"
)

type End struct {
	IncarnationID goalref.IncarnationID
	Author        plugin.BindingChoice
	EndedAt       time.Time
	Cause         EndCause
	Used          Usage
}

type Slot struct {
	Current   Current
	HistoryID string
	Last      *End
}

// A cleared slot never reuses the initial empty version. Settling charges
// changes the read model, but does not supersede the author's decision.
func (s Slot) Tag() string {
	last := ""
	if s.Last != nil {
		last = s.Last.IncarnationID.String()
	}
	return identity.DigestStrings("goalSlot", s.HistoryID, s.Current.Version().String(), last).String()
}
