package schedule

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
)

const IDPrefix = "sch_"

var ErrInvalidID = errors.New("schedule: invalid id")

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
		return scheduleIdentity{}, fmt.Errorf("%w: %w", ErrInvalidID, err)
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
