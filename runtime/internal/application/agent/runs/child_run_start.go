package runs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type ChildRunStartReservation struct {
	SessionID       identity.SessionID `json:"sessionId"`
	ExecutorID      string             `json:"executorId"`
	MemberID        string             `json:"memberId"`
	RunID           identity.RunID     `json:"runId"`
	ParentRunID     identity.RunID     `json:"parentRunId"`
	RootRunID       identity.RunID     `json:"rootRunId"`
	SegmentID       identity.SegmentID `json:"segmentId"`
	SpawnedByItemID identity.ItemID    `json:"spawnedByItemId"`
	ReservedAt      time.Time          `json:"reservedAt"`
}

func (c ChildRunStartReservation) Binding() ChildRunBinding {
	return ChildRunBinding{MemberID: c.MemberID, RunID: c.RunID, ParentRunID: c.ParentRunID}
}

func (c ChildRunStartReservation) Validate() error {
	if err := c.validateIdentity(); err != nil {
		return err
	}
	if err := c.Binding().Validate(); err != nil {
		return fmt.Errorf("child run start reservation binding: %w", err)
	}
	if c.RunID == c.RootRunID {
		return errors.New("child run start reservation has contradictory run identity")
	}
	if c.ReservedAt.IsZero() {
		return errors.New("child run start reservation has no reservation time")
	}
	return instant.Validate(c.ReservedAt)
}

func (c ChildRunStartReservation) validateIdentity() error {
	if err := c.SessionID.Validate(); err != nil {
		return fmt.Errorf("child run start reservation: %w", err)
	}
	if err := ValidateExecutor(c.ExecutorID); err != nil {
		return fmt.Errorf("child run start reservation: %w", err)
	}
	if err := c.SegmentID.Validate(); err != nil {
		return fmt.Errorf("child run start reservation: %w", err)
	}
	if err := c.SpawnedByItemID.Validate(); err != nil {
		return fmt.Errorf("child run start reservation: %w", err)
	}
	if err := c.RootRunID.Validate(); err != nil {
		return fmt.Errorf("child run start reservation: %w", err)
	}
	return nil
}

func (c ChildRunStartReservation) draft(model flamemodel.Selection, startedAt time.Time) run.Draft {
	return run.Draft{
		RunID:           c.RunID,
		SessionID:       c.SessionID,
		SpawnedByItemID: c.SpawnedByItemID,
		ParentRunID:     c.ParentRunID,
		RootRunID:       c.RootRunID,
		SegmentID:       c.SegmentID,
		ModelSelection:  model,
		CreatedAt:       startedAt,
	}
}

type StartedChildRun struct {
	reservation ChildRunStartReservation
	opening     OpeningCommit
}

func (s StartedChildRun) Reservation() ChildRunStartReservation { return s.reservation }

func (s StartedChildRun) Opening() OpeningCommit { return s.opening }

type ChildRunStartCommitter interface {
	ReserveChildRunStart(ctx context.Context, reservation ChildRunStartReservation) error
	AbortChildRunStart(ctx context.Context, reservation ChildRunStartReservation) error
}

type childRunReservationRequest struct {
	executorPayloadBase
	memberID  string
	spawnedBy identity.ItemID
	exchange  *executorRequest[ChildRunBinding]
}

type ChildRunReservationReceipt struct {
	exchange *executorRequest[ChildRunBinding]
}

// The committed Tool Item is the causal link. A model's call ID is only
// meaningful within the response that produced it.
func (a CallAdmission) ReserveChild(memberID string) (ExecutorEvent, ChildRunReservationReceipt) {
	exchange := newExecutorRequest[ChildRunBinding]()
	request := childRunReservationRequest{memberID: memberID, spawnedBy: a.toolItem, exchange: exchange}
	return ExecutorEvent{MemberID: a.memberID, Payload: request}, ChildRunReservationReceipt{exchange: exchange}
}

func (c ChildRunReservationReceipt) Await(ctx context.Context) (ChildRunBinding, error) {
	return c.exchange.await(ctx)
}

type ChildRunStartOutcome string

const (
	ChildRunStarted      ChildRunStartOutcome = "started"
	ChildRunStartAborted ChildRunStartOutcome = "aborted"
)

func (c ChildRunStartOutcome) Valid() bool {
	return c == ChildRunStarted || c == ChildRunStartAborted
}

func (c ChildRunStartOutcome) String() string {
	if !c.Valid() {
		return "invalid"
	}
	return string(c)
}

type childStart struct {
	reservation ChildRunStartReservation
	opening     OpeningCommit
	route       *executorRoute
	outcome     ChildRunStartOutcome
}

func (s *segmentPump) reserveChild(parentID string, request childRunReservationRequest) (ChildRunBinding, error) {
	parent, err := s.routes.resolve(parentID)
	if err != nil {
		return ChildRunBinding{}, err
	}
	if existing := s.childStarts[request.memberID]; existing != nil {
		reservation := existing.reservation
		if reservation.ParentRunID != parent.runID || reservation.SpawnedByItemID != request.spawnedBy {
			return ChildRunBinding{}, fmt.Errorf("runs: child member %q repeated a different start reservation", request.memberID)
		}
		return reservation.Binding(), nil
	}
	if s.routes.byMember[request.memberID] != nil {
		return ChildRunBinding{}, fmt.Errorf("runs: executor member %q already admitted", request.memberID)
	}
	reservation := ChildRunStartReservation{
		SessionID: s.spec.SessionID, ExecutorID: s.spec.ExecutorID, MemberID: request.memberID,
		RunID: s.segments.newRunID(), ParentRunID: parent.runID, RootRunID: s.spec.RunID,
		SegmentID: s.segments.newSegmentID(), SpawnedByItemID: request.spawnedBy,
		ReservedAt: s.segments.publications.nowUTC(),
	}
	if err := reservation.Validate(); err != nil {
		return ChildRunBinding{}, err
	}
	if err := s.segments.childStarts.ReserveChildRunStart(s.ownerCtx, reservation); err != nil {
		return ChildRunBinding{}, err
	}
	if s.childStarts == nil {
		s.childStarts = make(map[string]*childStart)
	}
	s.childStarts[request.memberID] = &childStart{reservation: reservation}
	return reservation.Binding(), nil
}

func (s *segmentPump) openChild(child *childStart) error {
	reservation := child.reservation
	parent := s.routes.byRunID[reservation.ParentRunID]
	draft := reservation.draft(parent.reducer.cfg.Opened.ModelSelection(), s.segments.publications.nowUTC())
	opened, err := run.Admit(draft)
	if err != nil {
		return fmt.Errorf("runs: admit child member %q: %w", reservation.MemberID, err)
	}
	opening, err := newAdmissionOpeningCommit(newRunCommitID(), draft, nil, nil, nil, nil)
	if err != nil {
		return fmt.Errorf("runs: child member %q opening: %w", reservation.MemberID, err)
	}
	child.opening = opening
	child.route = &executorRoute{
		memberID: reservation.MemberID, runID: opened.ID(), segmentID: opened.ActiveSegmentID(),
		lineage: opened.Lineage(),
		reducer: newReducer(reducerConfig{
			Opened: opened, Workspace: s.spec.Workspace, Isolated: s.spec.Isolated,
			Now: s.segments.publications.nowUTC,
		}),
	}
	return nil
}
