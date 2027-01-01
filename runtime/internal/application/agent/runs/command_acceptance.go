package runs

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var ErrCommandKeyConflict = errors.New("runs: idempotency key is already bound to another command")

const goalRoundKeyPrefix = "flame.goal-round/"

func ReservedCommandKey(key string) bool { return strings.HasPrefix(key, goalRoundKeyPrefix) }

func GoalRoundIdentity(sessionID identity.SessionID, incarnation goalref.IncarnationID, ordinal uint64, instructions string) *CommandIdentity {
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
	CommandStartOpening      CommandOperation = "start"
	CommandGoalRoundOpening  CommandOperation = "goalRound"
	CommandCompactionOpening CommandOperation = "compact"
	CommandResumeOpening     CommandOperation = "resume"
	CommandSteerInput        CommandOperation = "steer"
	CommandCancellation      CommandOperation = "cancel"
)

func (o CommandOperation) Valid() bool {
	switch o {
	case CommandStartOpening, CommandGoalRoundOpening, CommandCompactionOpening, CommandResumeOpening, CommandSteerInput, CommandCancellation:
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
	SessionID    identity.SessionID
	RunID        identity.RunID
	SegmentID    identity.SegmentID
	UserItemID   identity.ItemID
	CancelReason string
}

func (a CommandAcceptance) Validate() error {
	if a.Key == "" {
		return errors.New("command acceptance has no idempotency key")
	}
	if _, err := framevalue.ParseDigest(a.Fingerprint); err != nil {
		return fmt.Errorf("command acceptance fingerprint: %w", err)
	}
	if ReservedCommandKey(a.Key) != (a.Operation == CommandGoalRoundOpening) {
		return errors.New("command key cannot claim another opening namespace")
	}
	if (a.Operation == CommandGoalRoundOpening || a.Operation == CommandCompactionOpening) && !a.UserItemID.IsZero() {
		return errors.New("an opening without user input cannot claim a user item")
	}
	if !a.Operation.Valid() {
		return fmt.Errorf("command acceptance has unknown operation %q", a.Operation)
	}
	if err := errors.Join(a.SessionID.Validate(), a.RunID.Validate()); err != nil {
		return err
	}
	// A cancellation addresses the Run whichever Segment executes it.
	if a.Operation == CommandCancellation {
		if !a.SegmentID.IsZero() || !a.UserItemID.IsZero() {
			return errors.New("cancellation acceptance names more than its run")
		}
		return nil
	}
	if a.CancelReason != "" {
		return errors.New("only a cancellation acceptance has a cancellation reason")
	}
	if err := a.SegmentID.Validate(); err != nil {
		return err
	}
	if a.Operation == CommandStartOpening || a.Operation == CommandSteerInput {
		if err := a.UserItemID.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (a CommandAcceptance) Equal(b CommandAcceptance) bool {
	// A retry has its own request ID but must name the same admission.
	a.RequestID = b.RequestID
	return a == b
}

type CommandIdentity struct {
	RequestID   string
	Key         string
	Fingerprint string
}

func (c CommandIdentity) Validate() error {
	if c.Key == "" {
		return errors.New("command identity has no idempotency key")
	}
	if _, err := framevalue.ParseDigest(c.Fingerprint); err != nil {
		return fmt.Errorf("command identity fingerprint: %w", err)
	}
	return nil
}

type commandAcceptanceState uint8

const (
	commandAcceptanceAbsent commandAcceptanceState = iota
	commandAcceptanceForeign
	commandAcceptanceRecorded
)

type CommandAcceptanceRecord struct {
	state      commandAcceptanceState
	acceptance CommandAcceptance
}

func OccupiedCommandKey() CommandAcceptanceRecord {
	return CommandAcceptanceRecord{state: commandAcceptanceForeign}
}

func RecordedCommandAcceptance(acceptance CommandAcceptance) CommandAcceptanceRecord {
	return CommandAcceptanceRecord{state: commandAcceptanceRecorded, acceptance: acceptance}
}

func (r CommandAcceptanceRecord) Accepted() (CommandAcceptance, bool) {
	return r.acceptance, r.state == commandAcceptanceRecorded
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

func acceptCommand(key, requestFingerprint, requestID string, opening OpeningCommit) (CommandAcceptance, error) {
	acceptance := CommandAcceptance{
		Key:         key,
		Fingerprint: requestFingerprint,
		RequestID:   requestID,
	}
	if admission, present := opening.Admission(); present {
		acceptance.Operation = startOperation(key, admission.GoalIncarnationID)
		if admission.Compaction != nil {
			acceptance.Operation = CommandCompactionOpening
		}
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

func lookupAcceptedCommand(ctx context.Context, acceptances commandAcceptanceReader, command CommandIdentity, operation CommandOperation) (StartResult, bool, error) {
	record, err := acceptances.Lookup(ctx, command.Key)
	if err != nil {
		return StartResult{}, false, err
	}
	if record.Conflicts(operation, command.Fingerprint) {
		return StartResult{}, false, ErrCommandKeyConflict
	}
	accepted, found := record.Accepted()
	if !found {
		return StartResult{}, false, nil
	}
	return StartResult{RunID: accepted.RunID}, true, nil
}
