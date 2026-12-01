package project

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
)

var ErrBackgroundCapacity = errors.New("project background work is paused or its admission limit was reached")

type BackgroundPolicy struct {
	Revision     int64
	Paused       bool
	MaxActive    int
	MaxDailyRuns int
}

func (p BackgroundPolicy) Validate() error {
	if p.Revision < 0 || p.Revision >= 1<<53-1 || p.MaxActive < 1 || p.MaxActive > 32 ||
		p.MaxDailyRuns < 1 || p.MaxDailyRuns > 1000 {
		return ErrInvalid
	}
	return nil
}

type BackgroundEvent struct {
	ProjectID identity.ProjectID
	Name      string
	ID        string
	Version   string
	Title     string
}

const maxBackgroundSourceFieldBytes = 512

func (s BackgroundEvent) Validate() error {
	for _, value := range []string{s.Name, s.ID, s.Version, s.Title} {
		if strings.TrimSpace(value) == "" || len(value) > maxBackgroundSourceFieldBytes {
			return fmt.Errorf("%w: background event requires a bounded source name, ID, version and title", ErrInvalid)
		}
	}
	return nil
}

type BackgroundSource struct {
	BackgroundEvent
	extension.ContributionSource
}

type BackgroundRun struct {
	BackgroundSource
	SessionID  string
	RunID      string
	Status     string
	Outcome    string
	AdmittedAt time.Time
}

type BackgroundActivity struct {
	Policy   BackgroundPolicy
	Active   int
	Admitted int
	Recent   []BackgroundRun
}

func DailyWindow(now time.Time) (time.Time, time.Time) {
	start := now.UTC().Truncate(24 * time.Hour)
	return start, start.Add(24 * time.Hour)
}
