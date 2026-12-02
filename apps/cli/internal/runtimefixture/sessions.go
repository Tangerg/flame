package runtimefixture

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/packages/go-sdk/exactint"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

const (
	historyInputTokens     = 820
	historyOutputTokens    = 94
	historyCacheReadTokens = 512
	historyDuration        = 3 * time.Second
)

var errSessionRevisionExhausted = errors.New("mock: session revision is exhausted")

type sessionRevisionChanges uint64

func sessionEventRevisionChange() sessionRevisionChanges {
	return 1
}

func sessionEventRevisionChanges(count int) sessionRevisionChanges {
	if count < 0 {
		panic("mock: negative session event revision count")
	}
	return sessionRevisionChanges(count)
}

func sessionStatusRevisionChanges(session *sessionState, status protocol.SessionStatus) sessionRevisionChanges {
	if session.meta.Status == status {
		return 0
	}
	return 1
}

func (c sessionRevisionChanges) plus(other sessionRevisionChanges) sessionRevisionChanges {
	if uint64(other) > math.MaxUint64-uint64(c) {
		panic("mock: session revision change count overflow")
	}
	return c + other
}

func (s *sessionState) requireRevisionCapacity(changes sessionRevisionChanges) error {
	current, err := exactint.Restore(s.meta.Revision)
	if err != nil {
		return fmt.Errorf("mock: session revision: %w", err)
	}
	if uint64(changes) > exactint.Maximum-current.Value() {
		return errSessionRevisionExhausted
	}
	return nil
}

func (s *sessionState) commitMeta(candidate conversation.Session) error {
	committed, err := nextSessionMeta(s.meta, candidate)
	if err != nil {
		return err
	}
	s.meta = committed
	return nil
}

func nextSessionMeta(current, candidate conversation.Session) (conversation.Session, error) {
	revision, err := exactint.Restore(current.Revision)
	if err != nil {
		return conversation.Session{}, fmt.Errorf("mock: session revision: %w", err)
	}
	next, err := revision.Next()
	if err := classifySessionRevisionAdvance(err); err != nil {
		return conversation.Session{}, err
	}
	candidate.Revision = next.Value()
	return candidate, nil
}

func classifySessionRevisionAdvance(err error) error {
	if errors.Is(err, exactint.ErrExhausted) {
		return errSessionRevisionExhausted
	}
	return err
}

func (r *Runtime) ListSessions(ctx context.Context, query conversation.SessionQuery) (conversation.SessionPage, error) {
	if err := context.Cause(ctx); err != nil {
		return conversation.SessionPage{}, err
	}
	query, err := query.Normalize()
	if err != nil {
		return conversation.SessionPage{}, fmt.Errorf("mock: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	items := make([]conversation.Session, 0, len(r.sessions))
	needle := strings.ToLower(query.Search)
	workspace := query.Workspace
	for _, state := range r.sessions {
		if workspace != "" && state.meta.Workspace.Path != workspace {
			continue
		}
		if !strings.HasPrefix(state.meta.ID, query.IDPrefix) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(state.meta.Title+"\n"+state.meta.Workspace.Path+"\n"+state.meta.Workspace.RepositoryRoot), needle) {
			continue
		}
		items = append(items, state.meta)
	}
	slices.SortStableFunc(items, func(a, b conversation.Session) int {
		if a.Favorite != b.Favorite {
			if a.Favorite {
				return -1
			}
			return 1
		}
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})

	offset, err := pageOffset("session", query.Cursor, len(items))
	if err != nil {
		return conversation.SessionPage{}, err
	}
	limit, err := query.PageSize.Rows()
	if err != nil {
		return conversation.SessionPage{}, fmt.Errorf("mock: %w", err)
	}
	end := min(offset+limit, len(items))
	page := conversation.SessionPage{Items: slices.Clone(items[offset:end])}
	if end < len(items) {
		page.NextCursor = strconv.Itoa(end)
	}
	return page, nil
}

func pageOffset(collection, cursor string, length int) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	offset, err := strconv.Atoi(cursor)
	if err != nil || offset < 0 || offset > length {
		return 0, fmt.Errorf("mock: invalid %s page cursor %q", collection, cursor)
	}
	return offset, nil
}

func (r *Runtime) GetSession(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	if err := context.Cause(ctx); err != nil {
		return conversation.SessionSnapshot{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessionSnapshotLocked(id)
}

func (r *Runtime) ReadSessionTranscript(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	return r.GetSession(ctx, id)
}

func (r *Runtime) RecentAssistantReplies(ctx context.Context, id string) iter.Seq2[conversation.Block, error] {
	return func(yield func(conversation.Block, error) bool) {
		snapshot, err := r.GetSession(ctx, id)
		if err != nil {
			yield(conversation.Block{}, err)
			return
		}
		for _, block := range slices.Backward(snapshot.Transcript) {
			if block.Kind == conversation.BlockAssistant && !yield(block, nil) {
				return
			}
		}
	}
}

func (r *Runtime) ReadSessionRuns(ctx context.Context, id string) ([]conversation.Run, error) {
	snapshot, err := r.GetSession(ctx, id)
	return snapshot.Runs, err
}

func (r *Runtime) ReadRunTranscript(ctx context.Context, id string) ([]conversation.Block, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[id]
	if !ok {
		return nil, conversation.ErrRunNotFound
	}
	var blocks []conversation.Block
	for _, block := range r.sessions[run.sessionID].items {
		if block.RunID == id {
			blocks = append(blocks, block.Clone())
		}
	}
	return blocks, nil
}

func (r *Runtime) sessionSnapshotLocked(id string) (conversation.SessionSnapshot, error) {
	state, ok := r.sessions[id]
	if !ok {
		return conversation.SessionSnapshot{}, fmt.Errorf("%w: %s", conversation.ErrSessionNotFound, id)
	}
	snapshot := conversation.SessionSnapshot{
		Session:    state.meta,
		Transcript: make([]conversation.Block, len(state.items)),
		Runs:       make([]conversation.Run, 0, len(state.runs)),
		Plan:       conversation.ClonePlan(state.plan),
	}
	for i, block := range state.items {
		snapshot.Transcript[i] = block.Clone()
	}
	for _, runID := range state.runs {
		if run := r.runs[runID]; run != nil {
			snapshot.Runs = append(snapshot.Runs, projectRun(run))
		}
	}
	if active := r.runs[state.active]; active != nil {
		snapshot.Interrupts = conversation.CloneInterrupts(active.interrupts)
	}
	if err := snapshot.Validate(); err != nil {
		return conversation.SessionSnapshot{}, fmt.Errorf("mock: invalid session snapshot: %w", err)
	}
	return snapshot, nil
}

func (r *Runtime) CreateSession(ctx context.Context, workspace string) (conversation.Session, error) {
	if err := context.Cause(ctx); err != nil {
		return conversation.Session{}, err
	}
	if workspace == "" {
		var err error
		workspace, err = os.UserHomeDir()
		if err != nil {
			return conversation.Session{}, err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.newSessionState(r.identities.next(sessionIdentity), workspace)
	r.sessions[session.meta.ID] = session
	return session.meta, nil
}

func (r *Runtime) newSessionState(id, directory string) *sessionState {
	now := r.now()
	return &sessionState{meta: conversation.Session{
		ID: id, Title: "Untitled session", Status: protocol.SessionStatusIdle,
		Provider: defaultProvider, Model: defaultModel,
		Workspace: availableWorkspace(directory), CreatedAt: now, UpdatedAt: now, Revision: 1,
	}}
}

func (r *Runtime) UpdateSession(ctx context.Context, in conversation.UpdateSession) (conversation.Session, error) {
	if err := in.Validate(); err != nil {
		return conversation.Session{}, fmt.Errorf("mock: %w", err)
	}
	if err := context.Cause(ctx); err != nil {
		return conversation.Session{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.sessions[in.SessionID]
	if !ok {
		return conversation.Session{}, fmt.Errorf("%w: %s", conversation.ErrSessionNotFound, in.SessionID)
	}
	if in.ExpectedRevision != state.meta.Revision {
		return conversation.Session{}, fmt.Errorf("%w: session %s is at revision %d", conversation.ErrRevisionConflict, in.SessionID, state.meta.Revision)
	}
	candidate := state.meta
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		if title == "" {
			return conversation.Session{}, errors.New("mock: session title is empty")
		}
		candidate.Title = title
	}
	if in.Workspace != nil {
		candidate.Workspace = availableWorkspace(*in.Workspace)
	}
	if in.Model != nil {
		candidate.Provider = in.Model.Provider
		candidate.Model = in.Model.Model
		candidate.ReasoningEffort = ""
	}
	if in.Favorite != nil {
		candidate.Favorite = *in.Favorite
	}
	candidate.UpdatedAt = r.now()
	if err := state.commitMeta(candidate); err != nil {
		return conversation.Session{}, err
	}
	return state.meta, nil
}

func availableWorkspace(path string) workspace.Workspace {
	return workspace.Workspace{Path: path, RepositoryRoot: path, Availability: protocol.WorkspaceAvailable}
}

func (r *Runtime) ForkSession(ctx context.Context, in conversation.ForkSession, _ authoring.CommandID) (conversation.Session, error) {
	if err := context.Cause(ctx); err != nil {
		return conversation.Session{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	source, ok := r.sessions[in.SessionID]
	if !ok {
		return conversation.Session{}, fmt.Errorf("%w: %s", conversation.ErrSessionNotFound, in.SessionID)
	}
	boundary, err := r.resolveForkBoundary(source, in.FromRunID)
	if err != nil {
		return conversation.Session{}, err
	}
	id := r.identities.next(sessionIdentity)
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = source.meta.Title
	}
	now := r.now()
	meta := conversation.Session{
		ID: id, Title: title, Status: protocol.SessionStatusIdle,
		Provider: source.meta.Provider, Model: source.meta.Model, ReasoningEffort: source.meta.ReasoningEffort,
		Workspace: source.meta.Workspace, CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	state := &sessionState{meta: meta}
	if boundary.plan != nil {
		state.plan, err = commitInitialPlan(meta.ID, now, boundary.plan.State.Steps)
		if err != nil {
			return conversation.Session{}, fmt.Errorf("mock: fork plan: %w", err)
		}
	}
	r.sessions[id] = state
	return meta, nil
}

func (r *Runtime) RollbackSession(ctx context.Context, in conversation.RollbackSession) (conversation.RollbackRestoration, error) {
	if err := in.Validate(); err != nil {
		return conversation.RollbackRestoration{}, fmt.Errorf("mock: %w", err)
	}
	if err := context.Cause(ctx); err != nil {
		return conversation.RollbackRestoration{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.sessions[in.SessionID]
	if state == nil {
		return conversation.RollbackRestoration{}, fmt.Errorf("%w: %s", conversation.ErrSessionNotFound, in.SessionID)
	}
	var lastRoot string
	for _, id := range slices.Backward(state.runs) {
		if r.runs[id].lineage.IsRoot() {
			lastRoot = id
			break
		}
	}
	if in.ExpectedLastRootRunID != lastRoot || in.ExpectedWorkspacePath != state.meta.Workspace.Path {
		return conversation.RollbackRestoration{}, conversation.ErrRevisionConflict
	}
	if state.active != "" {
		return conversation.RollbackRestoration{}, fmt.Errorf("%w: %s", conversation.ErrSessionBusy, in.SessionID)
	}
	if in.FilesOnly() {
		return conversation.RollbackRestoration{}, nil
	}
	keep := -1
	if in.ToRunID != "" {
		keep = slices.Index(state.runs, in.ToRunID)
		if keep < 0 {
			return conversation.RollbackRestoration{}, fmt.Errorf("%w: %s", conversation.ErrRunNotFound, in.ToRunID)
		}
	}
	droppedIDs := slices.Clone(state.runs[keep+1:])
	droppedSet := make(map[string]struct{}, len(droppedIDs))
	result := conversation.RollbackRestoration{DroppedCount: len(droppedIDs)}
	planAtRun := maps.Clone(state.planAtRun)
	for _, runID := range droppedIDs {
		droppedSet[runID] = struct{}{}
		if result.OpeningText == "" && result.OpeningImages == 0 {
			result.OpeningText, result.OpeningImages = state.droppedOpening(runID)
		}
		delete(planAtRun, runID)
	}
	runs := slices.Clone(state.runs[:keep+1])
	items := slices.DeleteFunc(slices.Clone(state.items), func(block conversation.Block) bool {
		_, dropped := droppedSet[block.RunID]
		return dropped
	})
	var steps []protocol.PlanStep
	if in.ToRunID != "" {
		if boundary := state.planAtRun[in.ToRunID]; boundary != nil {
			steps = slices.Clone(boundary.State.Steps)
		}
	}
	plan, err := commitNextPlan(state.plan, state.meta.ID, r.now(), steps)
	if err != nil {
		return conversation.RollbackRestoration{}, fmt.Errorf("mock: rollback Plan: %w", err)
	}
	meta := state.meta
	meta.UpdatedAt = r.now()
	meta, err = nextSessionMeta(state.meta, meta)
	if err != nil {
		return conversation.RollbackRestoration{}, err
	}
	if err := result.ValidateFor(in.RollbackTarget); err != nil {
		return conversation.RollbackRestoration{}, fmt.Errorf("mock: %w", err)
	}
	for _, runID := range droppedIDs {
		delete(r.runs, runID)
	}
	state.runs = runs
	state.items = items
	state.planAtRun = planAtRun
	state.plan = plan
	state.meta = meta
	return result, nil
}

func (s *sessionState) droppedOpening(runID string) (string, int) {
	for _, block := range s.items {
		if block.RunID == runID && block.Kind == conversation.BlockUser {
			var images int
			for _, attachment := range block.Attachments {
				if attachment.Kind == protocol.ContentBlockImage {
					images++
				}
			}
			return block.Text, images
		}
	}
	return "", 0
}

type forkBoundary struct {
	plan *protocol.Plan
}

func (r *Runtime) resolveForkBoundary(source *sessionState, fromRunID string) (forkBoundary, error) {
	boundaryIndex := -1
	if fromRunID != "" {
		boundaryIndex = slices.Index(source.runs, fromRunID)
		if boundaryIndex < 0 || r.runs[fromRunID] == nil || r.runs[fromRunID].status != protocol.RunStatusFinished {
			return forkBoundary{}, fmt.Errorf("%w: %s", conversation.ErrRunNotFound, fromRunID)
		}
	} else {
		for i, runID := range slices.Backward(source.runs) {
			if run := r.runs[runID]; run != nil && run.status == protocol.RunStatusFinished {
				boundaryIndex = i
				break
			}
		}
	}
	if boundaryIndex < 0 {
		return forkBoundary{}, nil
	}

	boundaryRunID := source.runs[boundaryIndex]
	return forkBoundary{plan: conversation.ClonePlan(source.planAtRun[boundaryRunID])}, nil
}

func (r *Runtime) DeleteSession(ctx context.Context, in conversation.DeleteSession) error {
	if err := context.Cause(ctx); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.sessions[in.SessionID]
	if !ok {
		return fmt.Errorf("%w: %s", conversation.ErrSessionNotFound, in.SessionID)
	}
	if state.active != "" {
		return fmt.Errorf("%w: %s", conversation.ErrSessionBusy, in.SessionID)
	}
	for _, runID := range state.runs {
		delete(r.runs, runID)
	}
	delete(r.sessions, in.SessionID)
	return nil
}

func (r *Runtime) seedHistory() {
	state := r.sessions[demoSessionID]
	if state == nil {
		return
	}
	run := &runState{
		id: "run_demo_history", sessionID: state.meta.ID, provider: defaultProvider, model: defaultModel,
		lineage: conversation.RootRunLineage(),
		status:  protocol.RunStatusFinished, segments: make(map[string]*segmentState),
		outcome: conversation.Outcome{Status: protocol.OutcomeCompleted},
		usage:   conversation.Usage{InputTokens: historyInputTokens, OutputTokens: historyOutputTokens, CacheReadTokens: historyCacheReadTokens, Duration: historyDuration},
	}
	r.runs[run.id] = run
	r.runOrder = append(r.runOrder, run.id)
	state.runs = append(state.runs, run.id)
	state.items = append(state.items,
		conversation.Block{ID: "demo_prompt", RunID: run.id, Status: conversation.BlockStatusCompleted, Kind: conversation.BlockUser, Text: "Why is the cache expiry test flaky?"},
		conversation.Block{ID: "demo_answer", RunID: run.id, Status: conversation.BlockStatusCompleted, Kind: conversation.BlockAssistant, Text: "The fixed sleep races the janitor. Wait for its sweep signal instead."},
	)
	state.planAtRun = map[string]*protocol.Plan{run.id: nil}
}

func commitInitialPlan(sessionID string, at time.Time, steps []protocol.PlanStep) (*protocol.Plan, error) {
	return commitNextPlan(nil, sessionID, at, steps)
}

func commitNextPlan(
	previous *protocol.Plan,
	sessionID string,
	at time.Time,
	steps []protocol.PlanStep,
) (*protocol.Plan, error) {
	revision := exactint.First()
	if previous != nil {
		if previous.State == nil {
			return nil, errors.New("mock: previous Plan has no committed state")
		}
		current, err := exactint.Restore(previous.State.Revision)
		if err != nil {
			return nil, fmt.Errorf("mock: previous Plan revision: %w", err)
		}
		revision, err = current.Next()
		if err != nil {
			return nil, fmt.Errorf("mock: Plan revision: %w", err)
		}
	}
	committed := &protocol.Plan{SessionID: sessionID, State: &protocol.PlanState{
		Revision: revision.Value(), Steps: slices.Clone(steps), UpdatedAt: at,
	}}
	if err := protocol.ValidateWireTree(*committed); err != nil {
		return nil, err
	}
	return committed, nil
}
