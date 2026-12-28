package protocol

import (
	"encoding/json/jsontext"
	"errors"
	"slices"
	"time"
)

type Ref struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

//flame:enum
type ActorKind string

const (
	ActorOwner     ActorKind = "owner"
	ActorComponent ActorKind = "component"
	ActorBackend   ActorKind = "backend"
)

type Actor struct {
	ContextDigest string    `json:"contextDigest,omitempty"`
	Kind          ActorKind `json:"kind"`
	ID            string    `json:"id"`
	Source        *Source   `json:"source,omitzero"`
}

type Source struct {
	InstallationID string `json:"installationId"`
	Release        string `json:"release"`
	ContributionID string `json:"contributionId"`
	Contract       string `json:"contract"`
	ContractDigest string `json:"contractDigest"`
}

func sameSource(a, b *Source) bool {
	return a == b || a != nil && b != nil && *a == *b
}

type Receipt struct {
	Source      *Source   `json:"source,omitzero"`
	Operation   string    `json:"operation,omitempty"`
	Scope       string    `json:"scope"`
	Key         string    `json:"key"`
	Method      string    `json:"method"`
	RequestID   string    `json:"requestId"`
	DecidedAt   time.Time `json:"decidedAt"`
	LookupUntil time.Time `json:"lookupUntil,omitzero"`
	Refs        []Ref     `json:"refs"`
}

func (r Receipt) Clone() Receipt {
	if r.Source != nil {
		r.Source = new(*r.Source)
	}
	r.Refs = slices.Clone(r.Refs)
	return r
}

func (r Receipt) Equal(other Receipt) bool {
	return r.Key == other.Key && r.Scope == other.Scope && r.Method == other.Method &&
		r.Operation == other.Operation && sameSource(r.Source, other.Source) &&
		r.RequestID == other.RequestID && r.DecidedAt.Equal(other.DecidedAt) &&
		r.LookupUntil.Equal(other.LookupUntil) && slices.Equal(r.Refs, other.Refs)
}

type ComponentRef struct {
	ContextDigest string `json:"contextDigest"`
	ReleaseID
	ComponentID string `json:"componentId"`
}

type GetCommandRequest struct {
	Component     *ComponentRef `json:"component,omitzero"`
	Key           string        `json:"key"`
	WaitMs        int           `json:"waitMs,omitzero"`
	IncludeResult *bool         `json:"includeResult,omitzero"`
}

type RetireCommandRequest struct {
	Key string `json:"key"`
}

//flame:enum
type DecisionState string

const (
	DecisionDone        DecisionState = "done"
	DecisionPending     DecisionState = "pending"
	DecisionFailed      DecisionState = "failed"
	DecisionUnconfirmed DecisionState = "unconfirmed"
	DecisionRetired     DecisionState = "retired"
)

//flame:enum
type LookupState string

const (
	LookupAbsent     LookupState = "absent"
	LookupProcessing LookupState = "processing"
	LookupRejected   LookupState = "rejected"
	LookupAccepted   LookupState = "accepted"
	LookupRetired    LookupState = "retired"
	LookupExpired    LookupState = "expired"
)

//flame:enum
type RetirementPrior string

const (
	PriorAbsent         RetirementPrior = "absent"
	PriorAlreadyRetired RetirementPrior = "alreadyRetired"
)

//flame:enum
type BodyState string

const (
	BodyIncluded     BodyState = "included"
	BodyPending      BodyState = "pending"
	BodyRedacted     BodyState = "redacted"
	BodyExpired      BodyState = "expired"
	BodyNotRequested BodyState = "notRequested"
)

type Retirement struct {
	Key       string          `json:"key"`
	RetiredAt time.Time       `json:"retiredAt"`
	Prior     RetirementPrior `json:"prior"`
}

type CommandBody struct {
	State BodyState `json:"state"`
	Refs  []Ref     `json:"refs"`
}

type PluginFailure struct {
	Source    Source `json:"source"`
	Operation string `json:"operation"`
	PluginCallFailure
}

//flame:enum
type Recovery string

const (
	RecoverFix         Recovery = "fix"
	RecoverRefresh     Recovery = "refresh"
	RecoverLookup      Recovery = "lookup"
	RecoverWait        Recovery = "wait"
	RecoverReauthorize Recovery = "reauthorize"
	RecoverUpgrade     Recovery = "upgrade"
	RecoverReview      Recovery = "review"
	RecoverNone        Recovery = "none"
)

type FailureData struct {
	Code string `json:"code"`
	// What the code alone does not say, in English.
	Message      string         `json:"message,omitempty"`
	Recovery     Recovery       `json:"recovery"`
	Recorded     *bool          `json:"recorded,omitzero"`
	RequestID    string         `json:"requestId,omitempty"`
	Field        string         `json:"field,omitempty"`
	Ref          *Ref           `json:"ref,omitzero"`
	RetryAfterMS int64          `json:"retryAfterMs,omitzero"`
	Plugin       *PluginFailure `json:"plugin,omitzero"`
}

const PluginRefused = "plugin_refused"

type CommandDecision struct {
	Failure *FailureData   `json:"failure,omitzero"`
	State   DecisionState  `json:"state"`
	Receipt Receipt        `json:"receipt"`
	Value   jsontext.Value `json:"value,omitzero"`
}

type CommandLookup struct {
	Key        string           `json:"key"`
	State      LookupState      `json:"state"`
	Receipt    *Receipt         `json:"receipt,omitzero"`
	Decision   *CommandDecision `json:"decision,omitzero"`
	Rejection  *FailureData     `json:"rejection,omitzero"`
	Body       *CommandBody     `json:"body,omitzero"`
	Outcome    DecisionState    `json:"outcome,omitempty"`
	Retirement *Retirement      `json:"retirement,omitzero"`
}

// RunReferences remain available after the command body or history is gone.
// Only the receipt from the original store, method and key proves admission.
func (lookup CommandLookup) RunReferences(scope, method, key string) (sessionID, runID, itemID string, err error) {
	if err := lookup.verify(scope, method, key, nil); err != nil {
		return "", "", "", err
	}
	if lookup.Outcome != DecisionDone {
		return "", "", "", lookup.unavailable()
	}
	receipt := lookup.Receipt
	for _, ref := range receipt.Refs {
		var dest *string
		switch ref.Type {
		case "Session":
			dest = &sessionID
		case "Run":
			dest = &runID
		case "Item":
			dest = &itemID
		default:
			continue
		}
		if *dest != "" || ref.ID == "" {
			return "", "", "", ErrInvalidResponse
		}
		*dest = ref.ID
	}
	if ValidateSessionID(sessionID) != nil || ValidateRunID(runID) != nil || ((method == "runs.start" || method == "runs.steer") && ValidateItemID(itemID) != nil) {
		return "", "", "", ErrInvalidResponse
	}
	return sessionID, runID, itemID, nil
}

func (receipt Receipt) MatchesPlugin(binding InvocationTarget) bool {
	return receipt.Source != nil && *receipt.Source == binding.Source && receipt.Operation == binding.Operation
}

// CommandError carries the verified evidence even when a synchronous call
// cannot return a value. Transport failures have no such evidence.
type CommandError struct {
	Evidence CommandLookup
	cause    error
}

func (e *CommandError) Error() string { return e.cause.Error() }
func (e *CommandError) Unwrap() error { return e.cause }

func (lookup CommandLookup) commandError(cause error) error {
	if cause == nil || cause == ErrInvalidResponse {
		return cause
	}
	return &CommandError{Evidence: lookup, cause: cause}
}

func (receipt Receipt) FailureDecision(failure Failure) (*CommandDecision, error) {
	if failure == nil {
		return nil, ErrInvalidResponse
	}
	decision := &CommandDecision{Receipt: receipt}
	switch {
	case errors.Is(failure, ErrCommandProcessing):
		decision.State = DecisionPending
	case errors.Is(failure, ErrDispatchUnconfirmed):
		decision.State = DecisionUnconfirmed
		decision.Failure = new(failure.Problem())
	case errors.Is(failure, ErrPluginRefused), errors.Is(failure, ErrOutcomeUnknown), receipt.Source == nil:
		decision.State = DecisionFailed
		decision.Failure = new(failure.Problem())
	default:
		return nil, failure
	}
	return decision, nil
}

func (decision CommandDecision) commandError(cause error) error {
	lookup := CommandLookup{Key: decision.Receipt.Key, State: LookupAccepted, Outcome: decision.State, Receipt: &decision.Receipt, Decision: &decision, Body: &CommandBody{State: BodyIncluded}}
	return lookup.commandError(cause)
}

func (lookup CommandLookup) unavailable() error {
	switch lookup.Outcome {
	case DecisionPending:
		return lookup.commandError(ErrCommandProcessing)
	case DecisionDone, DecisionFailed:
		return lookup.commandError(ErrResultUnavailable)
	default:
		return lookup.commandError(ErrDispatchUnconfirmed)
	}
}

func (decision CommandDecision) PluginOutput(binding InvocationTarget) (*PluginOutput, error) {
	if !decision.Receipt.MatchesPlugin(binding) {
		return nil, ErrInvalidResponse
	}
	switch decision.State {
	case DecisionFailed:
		failure := decision.Failure
		if len(decision.Value) != 0 || failure == nil {
			return nil, ErrInvalidResponse
		}
		if failure.Code == ProblemOutcomeUnknown {
			return nil, decision.commandError(recordedRejection(*failure))
		}
		if failure.Code != PluginRefused || failure.Recovery != RecoverReview {
			return nil, ErrInvalidResponse
		}
		if failure.Plugin == nil {
			return nil, decision.commandError(ErrPluginRefused)
		}
		if failure.Plugin.Source != binding.Source || failure.Plugin.Operation != binding.Operation || failure.Plugin.Code == "" {
			return nil, ErrInvalidResponse
		}
		return nil, decision.commandError(ProviderRefusal(*failure.Plugin))
	case DecisionRetired:
		return nil, decision.commandError(WithRegistration(ProjectError(ErrCommandRetired), true))
	case DecisionPending:
		if len(decision.Value) != 0 || decision.Failure != nil {
			return nil, ErrInvalidResponse
		}
		return nil, decision.commandError(ErrCommandProcessing)
	case DecisionUnconfirmed:
		if len(decision.Value) != 0 || decision.Failure == nil {
			return nil, ErrInvalidResponse
		}
		return nil, decision.commandError(ErrDispatchUnconfirmed)
	case DecisionDone:
		var result PluginOutput
		if decision.Failure != nil || DecodeResponse(decision.Value, &result) != nil {
			return nil, ErrInvalidResponse
		}
		return &result, nil
	default:
		return nil, ErrInvalidResponse
	}
}

func (receipt Receipt) Matches(scope, method, key string, binding *InvocationTarget) bool {
	if scope == "" || key == "" || method == "" || receipt.Scope != scope || receipt.Key != key || receipt.Method != method || receipt.RequestID == "" {
		return false
	}
	if binding != nil {
		return receipt.MatchesPlugin(*binding)
	}
	return receipt.Source == nil && receipt.Operation == ""
}

// Final reports that the command has ended, although its result may no longer
// be available.
func (lookup CommandLookup) Final() bool {
	switch lookup.State {
	case LookupRejected, LookupRetired, LookupExpired:
		return true
	case LookupAccepted:
		return lookup.Outcome == DecisionDone || lookup.Outcome == DecisionFailed || lookup.Outcome == DecisionRetired
	default:
		return false
	}
}

// Settled reports that the lookup proves the end of this very command.
func (lookup CommandLookup) Settled(scope, method, key string, binding *InvocationTarget) bool {
	return lookup.Final() && !errors.Is(lookup.verify(scope, method, key, binding), ErrInvalidResponse)
}

func (lookup CommandLookup) verify(scope, method, key string, binding *InvocationTarget) error {
	receipt := lookup.Receipt
	if lookup.Key != key || key == "" || receipt != nil && !receipt.Matches(scope, method, key, binding) {
		return ErrInvalidResponse
	}
	switch lookup.State {
	case LookupRejected:
		if receipt == nil || lookup.Rejection == nil {
			return ErrInvalidResponse
		}
		return lookup.commandError(recordedRejection(*lookup.Rejection))
	case LookupRetired:
		if lookup.Retirement == nil || lookup.Retirement.Key != key {
			return ErrInvalidResponse
		}
		return lookup.commandError(WithRegistration(ProjectError(ErrCommandRetired), true))
	case LookupProcessing:
		return lookup.commandError(ErrCommandProcessing)
	case LookupAbsent, LookupExpired:
		return lookup.commandError(ErrDispatchUnconfirmed)
	case LookupAccepted:
		if receipt == nil || lookup.Body == nil || lookup.Outcome == "" || (lookup.Body.State == BodyIncluded) != (lookup.Decision != nil) {
			return ErrInvalidResponse
		}
		if decision := lookup.Decision; decision != nil && (lookup.Outcome != decision.State || !receipt.Equal(decision.Receipt)) {
			return ErrInvalidResponse
		}
		return nil
	default:
		return ErrInvalidResponse
	}
}

func recordedRejection(data FailureData) error {
	failure, err := DecodeRecordedFailure(data)
	if err != nil {
		return ErrInvalidResponse
	}
	return failure
}

func (lookup CommandLookup) PluginOutput(scope, method, key string, binding InvocationTarget) (*PluginOutput, error) {
	if err := lookup.verify(scope, method, key, &binding); err != nil {
		return nil, err
	}
	if lookup.Decision == nil {
		return nil, lookup.unavailable()
	}
	return lookup.Decision.PluginOutput(binding)
}

// Result decodes only a non-plugin decision that proves this exact
// command. A missing body must never be treated as a missing command.
func (lookup CommandLookup) Result[T any](scope, method, key string) (*T, error) {
	if err := lookup.verify(scope, method, key, nil); err != nil {
		return nil, err
	}
	decision := lookup.Decision
	if decision == nil {
		return nil, lookup.unavailable()
	}

	value, err := decision.ResultValue()
	if err != nil {
		return nil, err
	}
	var result T
	if DecodeResponse(value, &result) != nil {
		return nil, ErrInvalidResponse
	}
	return &result, nil
}

// ResultValue interprets the same non-plugin decision for synchronous calls
// and later lookups. The caller must first verify the receipt's identity.
func (decision CommandDecision) ResultValue() (jsontext.Value, error) {
	if decision.Receipt.Source != nil || decision.Receipt.Operation != "" {
		return nil, ErrInvalidResponse
	}
	switch decision.State {
	case DecisionFailed:
		if decision.Failure == nil || len(decision.Value) != 0 {
			return nil, ErrInvalidResponse
		}
		return nil, decision.commandError(recordedRejection(*decision.Failure))
	case DecisionPending:
		if decision.Failure == nil && len(decision.Value) == 0 {
			return nil, decision.commandError(ErrCommandProcessing)
		}
	case DecisionUnconfirmed:
		if len(decision.Value) == 0 && decision.Failure != nil {
			return nil, decision.commandError(ErrDispatchUnconfirmed)
		}
	case DecisionRetired:
		if decision.Failure == nil && len(decision.Value) == 0 {
			return nil, decision.commandError(WithRegistration(ProjectError(ErrCommandRetired), true))
		}
	case DecisionDone:
		if decision.Failure == nil && len(decision.Value) != 0 {
			return decision.Value, nil
		}
	}
	return nil, ErrInvalidResponse
}
