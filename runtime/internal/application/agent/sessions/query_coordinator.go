package sessions

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"

	"github.com/samber/lo"
)

const (
	runPageNamespace     = "runs"
	requestPageNamespace = "requests"
)

type queryTranscriptReader interface {
	LastOrdinal(context.Context, identity.SessionID) (int64, error)
	Item(ctx context.Context, itemID identity.ItemID) (transcript.Item, bool, error)
	WalkItems(context.Context, ItemFilter, ItemPosition, int, func(ItemRecord) (bool, error)) error
}

type queryPlanReader interface {
	Version(ctx context.Context, sessionID identity.SessionID, revision uint64) (plan.Current, error)
}

type querySessionReader interface {
	Get(context.Context, identity.SessionID) (session.Session, error)
	HistoryID(context.Context, identity.SessionID) (string, error)
	TrajectoryExportSize(context.Context, identity.SessionID) (int64, int64, error)
	PageTrajectory(context.Context, TrajectoryFilter, *TrajectoryPosition, int) ([]TrajectoryEntry, bool, error)
	Exists(ctx context.Context, sessionID identity.SessionID) (bool, error)
}

type QueryInterruptReader interface {
	Get(context.Context, identity.RunID) (runs.Pending, bool, error)
	RequestIndex(context.Context, RequestFilter, *RequestPosition, int) ([]RequestPosition, error)
}

type queryRunReader interface {
	Run(ctx context.Context, runID identity.RunID) (run.Run, bool, error)
	RunDetail(ctx context.Context, id identity.RunID) (RunDetail, error)
	PageRuns(ctx context.Context, filter RunPageFilter, before *run.PageAnchor, limit int) ([]RunRecord, error)
}

type QueryCoordinator struct {
	waitForSettlement func(context.Context, identity.SessionID) error
	annotations       trajectoryAnnotations
	toolAttempts      trajectoryTools
	material          MaterialReader
	readSnapshot      func(context.Context, func(context.Context) error) error
	modelInvocations  queryModelInvocationReader
	transcript        queryTranscriptReader
	interrupts        QueryInterruptReader
	runs              queryRunReader
	sessions          querySessionReader
	plan              queryPlanReader
}

type QueryDependencies struct {
	WaitForSettlement func(context.Context, identity.SessionID) error
	Annotations       trajectoryAnnotations
	ToolAttempts      trajectoryTools
	Material          MaterialReader
	ReadSnapshot      func(context.Context, func(context.Context) error) error
	ModelInvocations  queryModelInvocationReader
	Transcript        queryTranscriptReader
	Interrupts        QueryInterruptReader
	Runs              queryRunReader
	Sessions          querySessionReader
	Plan              queryPlanReader
}

func NewQueryCoordinator(deps QueryDependencies) (*QueryCoordinator, error) {
	required := []struct {
		name  string
		value any
	}{
		{"transcript reader", deps.Transcript},
		{"interrupt reader", deps.Interrupts},
		{"Run reader", deps.Runs},
		{"session reader", deps.Sessions},
		{"Plan reader", deps.Plan},
		{"model invocation reader", deps.ModelInvocations},
		{"snapshot read", deps.ReadSnapshot},
		{"session settlement", deps.WaitForSettlement},
		{"session views", deps.Material}, {"annotations", deps.Annotations}, {"tool attempts", deps.ToolAttempts},
	}
	for _, required := range required {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("sessions: query %s is required", required.name)
		}
	}
	return &QueryCoordinator{
		readSnapshot:      deps.ReadSnapshot,
		waitForSettlement: deps.WaitForSettlement,
		annotations:       deps.Annotations, toolAttempts: deps.ToolAttempts, material: deps.Material,
		transcript:       deps.Transcript,
		modelInvocations: deps.ModelInvocations,
		interrupts:       deps.Interrupts,
		runs:             deps.Runs,
		sessions:         deps.Sessions,
		plan:             deps.Plan,
	}, nil
}

func (c *QueryCoordinator) PlanState(ctx context.Context, sessionID identity.SessionID, historyID string, revision uint64) (plan.Current, error) {
	var state plan.Current
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		current, err := c.sessions.HistoryID(ctx, sessionID)
		if err != nil {
			return err
		}
		if current != historyID {
			return ErrHistoryChanged
		}
		state, err = c.plan.Version(ctx, sessionID, revision)
		return err
	})
	return state, err
}

func (c *QueryCoordinator) Run(ctx context.Context, runID identity.RunID) (run.Run, error) {
	value, found, err := c.runs.Run(ctx, runID)
	switch {
	case err != nil:
		return run.Run{}, err
	case !found:
		return run.Run{}, runs.ErrRunNotFound
	}
	return value, nil
}

type RunPageFilter struct {
	SessionID       identity.SessionID
	HistoryID       string
	RootRunID       identity.RunID
	ParentRunID     identity.RunID
	Statuses        []run.State
	IncludeChildren bool
}

type RunRecord struct {
	run.Run
	Background     *project.BackgroundSource
	HistoryID      string
	OpeningItemID  identity.ItemID
	TaskLabel      string
	RequestVersion string
	RequiredCount  int
}

type RunDetail struct {
	RunRecord
	LocalCallsUsed  int64
	CallLimit       int64
	UnknownOutcomes []transcript.Item
}

func (c *QueryCoordinator) RunDetail(ctx context.Context, runID identity.RunID, sessionID identity.SessionID, historyID string) (RunDetail, error) {
	value, err := c.runs.RunDetail(ctx, runID)
	switch {
	case err != nil:
		return RunDetail{}, err
	case value.SessionID() != sessionID:
		return RunDetail{}, runs.ErrRunNotFound
	case value.HistoryID != historyID:
		return RunDetail{}, ErrHistoryChanged
	}
	return value, nil
}

func (c *QueryCoordinator) ListRunPage(ctx context.Context, filter RunPageFilter, cursor string, size int) (pagination.Page[RunRecord], error) {
	filter.Statuses = normalizeStatuses(filter.Statuses)
	if err := filter.validate(); err != nil {
		return pagination.Page[RunRecord]{}, err
	}
	var result pagination.Page[RunRecord]
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		if !filter.SessionID.IsZero() {
			current, err := c.sessions.HistoryID(ctx, filter.SessionID)
			if err != nil {
				return err
			}
			if filter.HistoryID != "" && current != filter.HistoryID {
				return ErrHistoryChanged
			}
			filter.HistoryID = current
		}
		filters := []string{filter.SessionID.String(), filter.HistoryID, filter.RootRunID.String(), filter.ParentRunID.String(), statusFilter(filter.Statuses), strconv.FormatBool(filter.IncludeChildren)}
		before, err := runPageAnchor(cursor, runPageNamespace, filters)
		if err != nil {
			return err
		}
		rows, err := c.runs.PageRuns(ctx, filter, before, size+1)
		if err != nil {
			return err
		}
		result, err = pagination.PageOf(rows, size, runPageNamespace, filters, func(record RunRecord) []string {
			return []string{strconv.FormatInt(record.CreatedAt().UnixNano(), 10), record.ID().String()}
		})
		return err
	})
	return result, err
}

func (f RunPageFilter) validate() error {
	for _, status := range f.Statuses {
		if !status.Valid() {
			return fmt.Errorf("sessions: query Runs page has invalid status %q", status)
		}
	}
	return nil
}

func normalizeStatuses(statuses []run.State) []run.State {
	if len(statuses) == 0 {
		return nil
	}
	normalized := slices.Clone(statuses)
	slices.Sort(normalized)
	return slices.Compact(normalized)
}

func statusFilter(statuses []run.State) string {
	names := make([]string, 0, len(statuses))
	for _, status := range statuses {
		names = append(names, string(status))
	}
	return strings.Join(names, ",")
}

func (c *QueryCoordinator) requireRoot(ctx context.Context, runID identity.RunID) error {
	if runID.IsZero() {
		return nil
	}
	if err := runID.Validate(); err != nil {
		return fmt.Errorf("sessions: query root Run: %w", err)
	}
	run, found, err := c.runs.Run(ctx, runID)
	if err != nil || !found {
		return err
	}
	if run.Lineage().IsChild() {
		return fmt.Errorf("%w: run %q belongs to the tree rooted elsewhere", transcript.ErrNotRoot, runID)
	}
	return nil
}

// The Run identity makes the order total: two rows can share a nanosecond.
func runPageAnchor(cursor, method string, filters []string) (*run.PageAnchor, error) {
	anchor, err := pagination.Decode(cursor, method, filters)
	if err != nil {
		return nil, err
	}
	if len(anchor) == 0 {
		return nil, nil
	}
	if len(anchor) != 2 {
		return nil, pagination.ErrInvalidCursor
	}
	stamp, err := strconv.ParseInt(anchor[0], 10, 64)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	runID, err := identity.ParseRun(anchor[1])
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	position, err := run.NewPageAnchor(time.Unix(0, stamp), runID)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	return &position, nil
}
