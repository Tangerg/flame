package projects

import (
	"context"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type BackgroundRun struct {
	project.BackgroundSource
	SessionID  string
	RunID      string
	Status     run.State
	Ending     run.Ending
	Effects    []run.UnresolvedEffect
	FinishedAt time.Time
	AdmittedAt time.Time
}

type BackgroundActivity struct {
	Policy        project.BackgroundPolicy
	Active        int
	AdmittedToday int
	DailyResetAt  time.Time
	Recent        pagination.Page[BackgroundRun]
}

type BackgroundRead struct {
	AfterAdmission time.Time
	AfterRun       identity.RunID
	Limit          int
}

func (c *Coordinator) Background(ctx context.Context, id identity.ProjectID, cursor string, size int) (BackgroundActivity, error) {
	const namespace = "projects.background"
	filters := []string{id.String()}
	key, err := pagination.Decode(cursor, namespace, filters)
	if err != nil {
		return BackgroundActivity{}, err
	}
	read := BackgroundRead{Limit: size + 1}
	if len(key) != 0 {
		if len(key) != 2 {
			return BackgroundActivity{}, pagination.ErrInvalidCursor
		}
		admitted, err := strconv.ParseInt(key[0], 10, 64)
		if err != nil {
			return BackgroundActivity{}, pagination.ErrInvalidCursor
		}
		read.AfterAdmission = time.Unix(0, admitted).UTC()
		read.AfterRun, err = identity.ParseRun(key[1])
		if err != nil {
			return BackgroundActivity{}, pagination.ErrInvalidCursor
		}
	}
	activity, err := c.store.Background(ctx, id, c.now(), read)
	if err != nil {
		return BackgroundActivity{}, err
	}
	activity.Recent, err = pagination.PageOf(activity.Recent.Rows, size, namespace, filters, func(row BackgroundRun) []string {
		return []string{strconv.FormatInt(row.AdmittedAt.UnixNano(), 10), row.RunID}
	})
	return activity, err
}
