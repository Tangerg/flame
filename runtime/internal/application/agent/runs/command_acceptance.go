package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	flameidentity "github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var ErrCommandKeyConflict = errors.New("runs: idempotency key is already bound to another command")

const goalRoundKeyPrefix = "flame.goal-round/"

func ReservedCommandKey(key string) bool { return strings.HasPrefix(key, goalRoundKeyPrefix) }

func GoalRoundIdentity(sessionID flameidentity.SessionID, incarnation goalref.IncarnationID, ordinal uint64, instructions string) *CommandIdentity {
	scope := sessionID.String() + "\x00" + incarnation.String() + "\x00" + strconv.FormatUint(ordinal, 10)
	return &CommandIdentity{Key: goalRoundKeyPrefix + framevalue.Hash([]byte(scope)).String(), Fingerprint: framevalue.Hash([]byte(scope + "\x00" + instructions)).String()}
}

func startOperation(key string, goalIncarnation goalref.IncarnationID) CommandOperation {
	if ReservedCommandKey(key) && !goalIncarnation.IsZero() {
		return CommandGoalRoundOpening
	}
	return CommandStartOpening
}

type CommandOperation string

const (
	CommandStartOpening     CommandOperation = "start"
	CommandGoalRoundOpening CommandOperation = "goalRound"
	CommandResumeOpening    CommandOperation = "resume"
	CommandSteerInput       CommandOperation = "steer"
	CommandCancellation     CommandOperation = "cancel"
)

func (o CommandOperation) Valid() bool {
	switch o {
	case CommandStartOpening, CommandGoalRoundOpening, CommandResumeOpening, CommandSteerInput, CommandCancellation:
		return true
	default:
		return false
	}
}

type CommandAcceptance struct {
	RequestID    string
	Key          string
	Fingerprint  string
	Operation    CommandOperation
	SessionID    flameidentity.SessionID
	RunID        flameidentity.RunID
	SegmentID    flameidentity.SegmentID
	UserItemID   flameidentity.ItemID
	SteerInput   []transcript.ContentBlock
	CancelReason string
}

func (a CommandAcceptance) Validate() error {
	if a.Key == "" {
		return errors.New("runs: command acceptance has no idempotency key")
	}
	if _, err := framevalue.ParseDigest(a.Fingerprint); err != nil {
		return fmt.Errorf("runs: command acceptance fingerprint: %w", err)
	}
	if ReservedCommandKey(a.Key) != (a.Operation == CommandGoalRoundOpening) {
		return errors.New("runs: command key cannot claim another opening namespace")
	}
	if a.Operation == CommandGoalRoundOpening && !a.UserItemID.IsZero() {
		return errors.New("runs: autonomous opening cannot claim a user Item")
	}
	if !a.Operation.Valid() {
		return fmt.Errorf("runs: command acceptance has unknown operation %q", a.Operation)
	}
	if err := errors.Join(a.SessionID.Validate(), a.RunID.Validate()); err != nil {
		return err
	}
	// A cancellation addresses the Run whichever Segment executes it.
	if a.Operation == CommandCancellation {
		if !a.SegmentID.IsZero() || !a.UserItemID.IsZero() || len(a.SteerInput) != 0 {
			return errors.New("runs: cancellation acceptance names more than its Run")
		}
		return nil
	}
	if a.CancelReason != "" {
		return errors.New("runs: only a cancellation acceptance has a cancellation reason")
	}
	if err := a.SegmentID.Validate(); err != nil {
		return err
	}
	if a.Operation == CommandStartOpening || a.Operation == CommandSteerInput {
		if err := a.UserItemID.Validate(); err != nil {
			return err
		}
	}
	if a.Operation == CommandSteerInput {
		_, err := MaterializeUserMessage(a.SteerInput)
		return err
	}
	if len(a.SteerInput) != 0 {
		return errors.New("runs: opening acceptance contains steer input")
	}
	return nil
}

func (a CommandAcceptance) Clone() CommandAcceptance {
	a.SteerInput = transcript.CloneContent(a.SteerInput)
	return a
}

func (a CommandAcceptance) Equal(b CommandAcceptance) bool {
	return a.Key == b.Key && a.Fingerprint == b.Fingerprint && a.Operation == b.Operation && a.SessionID == b.SessionID && a.RunID == b.RunID && a.SegmentID == b.SegmentID && a.UserItemID == b.UserItemID && a.CancelReason == b.CancelReason && slices.EqualFunc(a.SteerInput, b.SteerInput, transcript.ContentBlock.Equal)
}

type CommandIdentity struct {
	RequestID   string
	Key         string
	Fingerprint string
}

func (c CommandIdentity) Validate() error {
	if c.Key == "" {
		return errors.New("runs: command identity has no idempotency key")
	}
	if _, err := framevalue.ParseDigest(c.Fingerprint); err != nil {
		return fmt.Errorf("runs: command identity fingerprint: %w", err)
	}
	return nil
}

type commandAcceptanceState uint8

const (
	commandAcceptanceAbsent commandAcceptanceState = iota
	commandAcceptanceForeign
	commandAcceptanceRetained
	commandAcceptanceRetired
)

type CommandAcceptanceRecord struct {
	state      commandAcceptanceState
	acceptance CommandAcceptance
}

func OccupiedCommandKey() CommandAcceptanceRecord {
	return CommandAcceptanceRecord{state: commandAcceptanceForeign}
}

func RecordedCommandAcceptance(acceptance CommandAcceptance, materialRetained bool) CommandAcceptanceRecord {
	state := commandAcceptanceRetired
	if materialRetained {
		state = commandAcceptanceRetained
	}
	return CommandAcceptanceRecord{state: state, acceptance: acceptance}
}

func (r CommandAcceptanceRecord) Accepted() (CommandAcceptance, bool) {
	return r.acceptance, r.state == commandAcceptanceRetained || r.state == commandAcceptanceRetired
}

func (r CommandAcceptanceRecord) RetainsMaterial() bool {
	return r.state == commandAcceptanceRetained
}

func (r CommandAcceptanceRecord) Foreign() bool {
	return r.state == commandAcceptanceForeign
}

func (r CommandAcceptanceRecord) Conflicts(operation CommandOperation, fingerprint string) bool {
	accepted, found := r.Accepted()
	return r.Foreign() || found && (accepted.Operation != operation || accepted.Fingerprint != fingerprint)
}

type commandAcceptanceReader interface {
	Lookup(ctx context.Context, key string) (CommandAcceptanceRecord, error)
}

func (c *Coordinator) LookupCommandAcceptance(ctx context.Context, key string) (CommandAcceptanceRecord, error) {
	if key == "" {
		return CommandAcceptanceRecord{}, nil
	}
	return c.commandAcceptances.Lookup(ctx, key)
}

func acceptCommand(key, requestFingerprint, requestID string, opening OpeningCommit) (CommandAcceptance, error) {
	acceptance := CommandAcceptance{
		Key:         key,
		Fingerprint: requestFingerprint,
		RequestID:   requestID,
	}
	if admission, present := opening.Admission(); present {
		acceptance.Operation = startOperation(key, admission.GoalIncarnationID)
	} else if _, present := opening.Resume(); present {
		acceptance.Operation = CommandResumeOpening
	} else {
		return CommandAcceptance{}, errors.New("runs: command acceptance has no opening")
	}
	sessionID, runID, segmentID, err := opening.OwnerIdentity()
	if err != nil {
		return CommandAcceptance{}, err
	}
	acceptance.SessionID, acceptance.RunID, acceptance.SegmentID = sessionID, runID, segmentID
	userItemID, err := opening.UserInputItemID()
	if err != nil {
		return CommandAcceptance{}, err
	}
	acceptance.UserItemID = userItemID
	if err := acceptance.Validate(); err != nil {
		return CommandAcceptance{}, err
	}
	return acceptance, nil
}

func lookupAcceptedCommand(ctx context.Context, acceptances commandAcceptanceReader, identity CommandIdentity, operation CommandOperation) (StartResult, bool, error) {
	record, err := acceptances.Lookup(ctx, identity.Key)
	if err != nil {
		return StartResult{}, false, err
	}
	if record.Conflicts(operation, identity.Fingerprint) {
		return StartResult{}, false, ErrCommandKeyConflict
	}
	accepted, found := record.Accepted()
	if !found {
		return StartResult{}, false, nil
	}
	return StartResult{RunID: accepted.RunID}, true, nil
}
