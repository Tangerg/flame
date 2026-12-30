package sessions

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	runPageNamespace     = "runs"
	requestPageNamespace = "requests"
)

type queryTranscriptReader interface {
	LastOrdinal(context.Context, identity.SessionID) (int64, error)
	ItemsByID(context.Context, []identity.ItemID) (map[identity.ItemID]transcript.Item, error)

	// WalkItems returns the position to resume after, or zero when the filter is exhausted.
	WalkItems(context.Context, ItemFilter, ItemPosition, int, ItemConsumer) (ItemPosition, error)
}

type querySessionReader interface {
	HistoryID(context.Context, identity.SessionID) (string, error)
	TrajectoryExportSize(context.Context, identity.SessionID) (records, bytes int64, err error)
	PageTrajectory(context.Context, TrajectoryFilter, *TrajectoryPosition, int) ([]TrajectoryEntry, bool, error)
	Exists(ctx context.Context, sessionID identity.SessionID) (bool, error)
}

type QueryInterruptReader interface {
	Get(context.Context, identity.RunID) (runs.Pending, bool, error)
	RequestSources(context.Context, []identity.RunID) ([]RequestSource, error)
	RequestIndex(context.Context, RequestFilter, *RequestPosition, int) ([]RequestPosition, error)
}

type queryRunReader interface {
	Run(ctx context.Context, runID identity.RunID) (run.Run, bool, error)
	RunDetail(ctx context.Context, id identity.RunID) (RunDetail, error)
	PageRuns(ctx context.Context, filter RunPageFilter, before *run.PageAnchor, limit int) ([]RunRecord, error)
	RunTrees(ctx context.Context, members []identity.RunID) ([]RunRecord, error)
}

type QueryCoordinator struct {
	waitForSettlement func(context.Context, identity.SessionID) error
	annotations       trajectoryAnnotations
	toolAttempts      trajectoryTools
	material          MaterialReader
	readSnapshot      func(context.Context, func(context.Context) error) error
	modelCalls        modelCallReader
	transcript        queryTranscriptReader
	interrupts        QueryInterruptReader
	runs              queryRunReader
	sessions          querySessionReader
}

type QueryDependencies struct {
	WaitForSettlement func(context.Context, identity.SessionID) error
	Annotations       trajectoryAnnotations
	ToolAttempts      trajectoryTools
	Material          MaterialReader
	ReadSnapshot      func(context.Context, func(context.Context) error) error
	ModelCalls        modelCallReader
	Transcript        queryTranscriptReader
	Interrupts        QueryInterruptReader
	Runs              queryRunReader
	Sessions          querySessionReader
}

func NewQueryCoordinator(deps QueryDependencies) (*QueryCoordinator, error) {
	if err := dependency.Require("sessions: query", dependency.Set{
		"transcript reader":  deps.Transcript,
		"interrupt reader":   deps.Interrupts,
		"run reader":         deps.Runs,
		"session reader":     deps.Sessions,
		"model call reader":  deps.ModelCalls,
		"snapshot read":      deps.ReadSnapshot,
		"session settlement": deps.WaitForSettlement,
		"session views":      deps.Material,
		"annotations":        deps.Annotations,
		"tool attempts":      deps.ToolAttempts,
	}); err != nil {
		return nil, err
	}
	return &QueryCoordinator{
		readSnapshot:      deps.ReadSnapshot,
		waitForSettlement: deps.WaitForSettlement,
		annotations:       deps.Annotations, toolAttempts: deps.ToolAttempts, material: deps.Material,
		transcript: deps.Transcript,
		modelCalls: deps.ModelCalls,
		interrupts: deps.Interrupts,
		runs:       deps.Runs,
		sessions:   deps.Sessions,
	}, nil
}

func (c *QueryCoordinator) checkHistory(ctx context.Context, id identity.SessionID, history string) error {
	current, err := c.sessions.HistoryID(ctx, id)
	if err != nil {
		return err
	}
	if current != history {
		return ErrHistoryChanged
	}
	return nil
}

// A list may start without a history. Bind its cursor to the one it reads.
func (c *QueryCoordinator) bindPageHistory(ctx context.Context, id identity.SessionID, history *string) error {
	if id.IsZero() {
		return nil
	}
	if *history != "" {
		return c.checkHistory(ctx, id, *history)
	}
	current, err := c.sessions.HistoryID(ctx, id)
	if err != nil {
		return err
	}
	*history = current
	return nil
}

func (c *QueryCoordinator) Run(ctx context.Context, runID identity.RunID, sessionID identity.SessionID, historyID string) (run.Run, error) {
	var value run.Run
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		work, err := c.runInSession(ctx, runID, sessionID)
		if err != nil {
			return err
		}
		if err := c.checkHistory(ctx, sessionID, historyID); err != nil {
			return err
		}
		value = work
		return nil
	})
	return value, err
}

func (c *QueryCoordinator) runInSession(ctx context.Context, runID identity.RunID, sessionID identity.SessionID) (run.Run, error) {
	value, found, err := c.runs.Run(ctx, runID)
	switch {
	case err != nil:
		return run.Run{}, err
	case !found || value.SessionID() != sessionID:
		return run.Run{}, runs.ErrNotFound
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

type RunState struct {
	run.Run
	HistoryID      string
	RequestVersion string
	RequiredCount  int
}

type RunRecord struct {
	RunState
	Background       *project.BackgroundSource
	OpeningItemID    identity.ItemID
	OpeningKeyDigest string
	TaskLabel        string
	Usage            RunUsage
}

type RunDetail struct {
	RunRecord
	LocalCallsUsed  int64
	CallLimit       int64
	UnknownOutcomes []transcript.Item
}

func (c *QueryCoordinator) RunDetail(ctx context.Context, runID identity.RunID, sessionID identity.SessionID, historyID string) (RunDetail, error) {
	value, err := c.runs.RunDetail(ctx, runID)
	if err != nil {
		return RunDetail{}, err
	}
	if err := checkRunSession(value.Run, value.HistoryID, sessionID, historyID); err != nil {
		return RunDetail{}, err
	}
	return value, nil
}

func checkRunSession(work run.Run, history string, sessionID identity.SessionID, historyID string) error {
	if work.SessionID() != sessionID {
		return runs.ErrNotFound
	}
	if history != historyID {
		return ErrHistoryChanged
	}
	return nil
}

func (c *QueryCoordinator) ListRunPage(ctx context.Context, filter RunPageFilter, cursor string, size int) (pagination.Page[RunRecord], error) {
	filter.Statuses = normalizeStatuses(filter.Statuses)
	if err := filter.validate(); err != nil {
		return pagination.Page[RunRecord]{}, err
	}
	var result pagination.Page[RunRecord]
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		if err := c.bindPageHistory(ctx, filter.SessionID, &filter.HistoryID); err != nil {
			return err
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
			return fmt.Errorf("sessions: query runs page has invalid status %q", status)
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
		return fmt.Errorf("sessions: query root run: %w", err)
	}
	stored, found, err := c.runs.Run(ctx, runID)
	if err != nil || !found {
		return err
	}
	if stored.Lineage().IsChild() {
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
