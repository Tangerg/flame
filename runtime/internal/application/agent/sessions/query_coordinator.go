package sessions

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	runPageNamespace     = "runs"
	requestPageNamespace = "requests"
)

type queryTranscriptReader interface {
	TraceItems(context.Context, TrajectoryFilter, TrajectoryItems) error
	HasInput(context.Context, identity.SessionID, identity.ItemID) (bool, error)
	InputAttachment(context.Context, identity.SessionID, identity.ItemID, int) (transcript.ContentBlock, error)
	LastOrdinal(context.Context, identity.SessionID) (int64, error)
	ResultOrigins(context.Context, []string, bool) ([]ResultOrigin, error)
	ItemsByID(context.Context, []identity.ItemID) (map[identity.ItemID]transcript.Item, error)

	// WalkItems returns the position to resume after, or zero when the filter is exhausted.
	WalkItems(context.Context, ItemFilter, ItemPosition, int, ItemConsumer) (ItemPosition, error)
}

type querySessionReader interface {
	Get(context.Context, identity.SessionID) (session.Session, error)
	HistoryID(context.Context, identity.SessionID) (string, error)
	CheckHistory(context.Context, identity.SessionID, string) error
	TrajectoryExportSize(context.Context, identity.SessionID) (records, bytes int64, err error)
	TraceRunsAndCalls(context.Context, TrajectoryFilter, TrajectoryList) error
	ExportRunsAndCalls(context.Context, identity.SessionID, bool, CallView, TrajectoryExport) error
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
	PageRuns(ctx context.Context, filter RunPageFilter, before int64, limit int) ([]RunRecord, error)
	RunTrees(ctx context.Context, members []identity.RunID) ([]RunRecord, error)
}

type QueryCoordinator struct {
	waitForSettlement func(context.Context, identity.SessionID) error
	material          MaterialReader
	readSnapshot      func(context.Context, func(context.Context) error) error
	modelCalls        modelCallReader
	conversations     conversationReader
	contexts          contextEstimator
	transcript        queryTranscriptReader
	interrupts        QueryInterruptReader
	runs              queryRunReader
	sessions          querySessionReader
}

type QueryDependencies struct {
	WaitForSettlement func(context.Context, identity.SessionID) error
	Material          MaterialReader
	ReadSnapshot      func(context.Context, func(context.Context) error) error
	ModelCalls        modelCallReader
	Conversations     conversationReader
	Contexts          contextEstimator
	Transcript        queryTranscriptReader
	Interrupts        QueryInterruptReader
	Runs              queryRunReader
	Sessions          querySessionReader
}

func NewQueryCoordinator(deps QueryDependencies) (*QueryCoordinator, error) {
	if err := dependency.Require("sessions: query", dependency.Set{
		"transcript reader":   deps.Transcript,
		"interrupt reader":    deps.Interrupts,
		"run reader":          deps.Runs,
		"session reader":      deps.Sessions,
		"model call reader":   deps.ModelCalls,
		"conversation reader": deps.Conversations,
		"context estimator":   deps.Contexts,
		"snapshot read":       deps.ReadSnapshot,
		"session settlement":  deps.WaitForSettlement,
		"session views":       deps.Material,
	}); err != nil {
		return nil, err
	}
	return &QueryCoordinator{
		readSnapshot:      deps.ReadSnapshot,
		waitForSettlement: deps.WaitForSettlement,
		material:          deps.Material,
		transcript:        deps.Transcript,
		modelCalls:        deps.ModelCalls,
		conversations:     deps.Conversations,
		contexts:          deps.Contexts,
		interrupts:        deps.Interrupts,
		runs:              deps.Runs,
		sessions:          deps.Sessions,
	}, nil
}

// A list may start without a history. Bind its cursor to the one it reads.
func (c *QueryCoordinator) bindPageHistory(ctx context.Context, id identity.SessionID, history *string) error {
	if id.IsZero() {
		return nil
	}
	if *history != "" {
		return c.sessions.CheckHistory(ctx, id, *history)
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
		if err := c.sessions.CheckHistory(ctx, sessionID, historyID); err != nil {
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
	Ordinal          int64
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
		key, err := pagination.Decode(cursor, runPageNamespace, filters)
		if err != nil {
			return err
		}
		var before int64
		if len(key) > 0 {
			if len(key) != 1 {
				return pagination.ErrInvalidCursor
			}
			before, err = strconv.ParseInt(key[0], 10, 64)
			if err != nil || before <= 0 {
				return pagination.ErrInvalidCursor
			}
		}
		rows, err := c.runs.PageRuns(ctx, filter, before, size+1)
		if err != nil {
			return err
		}
		result, err = pagination.PageOf(rows, size, runPageNamespace, filters, func(record RunRecord) []string {
			return []string{strconv.FormatInt(record.Ordinal, 10)}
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
