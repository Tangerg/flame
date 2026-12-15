package schedule

import (
	"strings"

	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/identity"
)

const IDPrefix = "sch_"

var ErrInvalidID = errkind.New("schedule: invalid id")

type scheduleIdentity struct{ text string }

func (i scheduleIdentity) String() string { return i.text }

func (i scheduleIdentity) validate() error {
	if i.text == "" {
		return errIDRequired
	}
	return nil
}

func parseScheduleID(text string) (scheduleIdentity, error) {
	if err := identity.ValidateResource("schedule", text, identity.MaximumResourceCharacters); err != nil {
		return scheduleIdentity{}, ErrInvalidID.Wrap(err)
	}
	if suffix, ok := strings.CutPrefix(text, IDPrefix); !ok || suffix == "" {
		return scheduleIdentity{}, ErrInvalidID
	}
	return scheduleIdentity{text: text}, nil
}

func ValidateID(text string) error {
	_, err := parseScheduleID(text)
	return err
}
