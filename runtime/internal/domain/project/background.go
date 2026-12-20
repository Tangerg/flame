package project

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var ErrBackgroundCapacity = errors.New("project background work is paused or its admission limit was reached")

const (
	MinBackgroundRuns       = 1
	MaxActiveBackgroundRuns = 32
	MaxDailyBackgroundRuns  = 1000
)

type BackgroundPolicy struct {
	Revision     int64
	Paused       bool
	MaxActive    int
	MaxDailyRuns int
}

func DefaultBackgroundPolicy() BackgroundPolicy {
	return BackgroundPolicy{MaxActive: 2, MaxDailyRuns: 20}
}

func (p BackgroundPolicy) Validate() error {
	if p.Revision < 0 || p.Revision >= exactint.Maximum ||
		p.MaxActive < MinBackgroundRuns || p.MaxActive > MaxActiveBackgroundRuns ||
		p.MaxDailyRuns < MinBackgroundRuns || p.MaxDailyRuns > MaxDailyBackgroundRuns {
		return ErrInvalid
	}
	return nil
}

func (p BackgroundPolicy) AllowsRun(active, admittedToday int) bool {
	return !p.Paused && active < p.MaxActive && admittedToday < p.MaxDailyRuns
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
	Contract       string
	ContractDigest string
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
	// DailyResetAt ends the window that Admitted counts.
	DailyResetAt time.Time
	Recent       []BackgroundRun
}

func DailyWindow(now time.Time) (time.Time, time.Time) {
	start := now.UTC().Truncate(24 * time.Hour)
	return start, start.Add(24 * time.Hour)
}
