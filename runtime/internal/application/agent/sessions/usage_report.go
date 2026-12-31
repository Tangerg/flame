package sessions

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

var ErrUsageRange = errors.New("sessions: invalid usage range")

type UsageDimension string

const (
	UsageDay      UsageDimension = "day"
	UsageProvider UsageDimension = "provider"
	UsageModel    UsageDimension = "model"
	UsageUse      UsageDimension = "use"
	UsageSession  UsageDimension = "session"
	UsageProject  UsageDimension = "project"
)

type UsageFilter struct {
	SessionID       identity.SessionID
	ProjectID       identity.ProjectID
	RunID           identity.RunID
	Provider, Model string
	From, Until     time.Time
	Zone            *time.Location
	GroupBy         []UsageDimension
}

type UsageBucket struct {
	Day, Provider, Model, Use, SessionID, ProjectID string
	modelcall.Summary
}

// An evidence change invalidates the entire report, even if none of the
// buckets before the requested page changed.
type UsageSnapshot struct {
	Totals         modelcall.Summary
	Sessions, Runs int
	Evidence       string
}

type UsageReport struct {
	UsageSnapshot
	Page              pagination.Page[UsageBucket]
	ObservedAt, Until time.Time
}

func (c *QueryCoordinator) UsageReport(ctx context.Context, f UsageFilter, limit int, cursor string) (UsageReport, error) {
	const namespace = "usage.report"
	if f.Zone == nil || f.Zone == time.Local || instant.Validate(f.From, f.Until) != nil {
		return UsageReport{}, ErrUsageRange
	}
	filters := []string{
		f.SessionID.String(), f.ProjectID.String(), f.RunID.String(), f.Provider, f.Model,
		f.From.UTC().Format(time.RFC3339Nano), f.Until.UTC().Format(time.RFC3339Nano), f.Zone.String(),
	}
	for _, dimension := range f.GroupBy {
		filters = append(filters, string(dimension))
	}
	key, err := pagination.Decode(cursor, namespace, filters)
	if err != nil {
		return UsageReport{}, err
	}
	var offset int
	var observed time.Time
	if key == nil {
		observed = time.Now().UTC()
	} else {
		if len(key) != 3 {
			return UsageReport{}, pagination.ErrInvalidCursor
		}
		observed, err = time.Parse(time.RFC3339Nano, key[0])
		if err != nil || observed.IsZero() || instant.Validate(observed) != nil {
			return UsageReport{}, pagination.ErrInvalidCursor
		}
		offset, err = strconv.Atoi(key[1])
		if err != nil || offset <= 0 {
			return UsageReport{}, pagination.ErrInvalidCursor
		}
	}
	if f.Until.IsZero() {
		f.Until = observed
	}
	if !f.From.IsZero() && !f.From.Before(f.Until) {
		return UsageReport{}, ErrUsageRange
	}
	snapshot, rows, err := c.modelCalls.Usage(ctx, f, offset, limit+1)
	if err != nil {
		return UsageReport{}, err
	}
	if key != nil && snapshot.Evidence != key[2] {
		return UsageReport{}, pagination.ErrInvalidCursor
	}
	page, err := pagination.PageOf(rows, limit, namespace, filters, func(UsageBucket) []string {
		return []string{observed.Format(time.RFC3339Nano), strconv.Itoa(offset + limit), snapshot.Evidence}
	})
	if err != nil {
		return UsageReport{}, err
	}
	return UsageReport{UsageSnapshot: snapshot, Page: page, ObservedAt: observed, Until: f.Until}, nil
}
