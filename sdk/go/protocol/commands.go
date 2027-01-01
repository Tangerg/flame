package protocol

import (
	"encoding/json/jsontext"
	"errors"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"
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

// RunAdmission identifies the committed target even when its history is gone.
// A retained Run ID can appear in another history after a restore.
type RunAdmission struct {
	SessionKey
	RunID      string
	UserItemID string
	Retired    bool
}

func (l CommandLookup) RunAdmission(scope, method, key string) (RunAdmission, error) {
	if err := l.verify(scope, method, key, nil); err != nil {
		return RunAdmission{}, err
	}
	if l.Outcome != DecisionDone {
		return RunAdmission{}, l.unavailable()
	}
	admission := RunAdmission{Retired: l.Body.State == BodyExpired}
	for _, ref := range l.Receipt.Refs {
		var dest *string
		switch ref.Type {
		case "Session":
			dest = &admission.SessionID
		case "History":
			dest = &admission.HistoryID
		case "Run":
			dest = &admission.RunID
		case "Item":
			dest = &admission.UserItemID
		default:
			continue
		}
		if *dest != "" || ref.ID == "" {
			return RunAdmission{}, ErrInvalidResponse
		}
		*dest = ref.ID
	}
	if identity.ValidateSession(admission.SessionID) != nil || admission.HistoryID == "" || identity.ValidateRun(admission.RunID) != nil {
		return RunAdmission{}, ErrInvalidResponse
	}
	switch method {
	case "runs.start", "runs.steer":
		if admission.UserItemID == "" {
			return RunAdmission{}, ErrInvalidResponse
		}
	case "runs.respond":
	case "runs.cancel":
		if admission.UserItemID != "" {
			return RunAdmission{}, ErrInvalidResponse
		}
	default:
		return RunAdmission{}, ErrInvalidResponse
	}
	if admission.UserItemID != "" && identity.ValidateItem(admission.UserItemID) != nil {
		return RunAdmission{}, ErrInvalidResponse
	}
	return admission, nil
}

func (r Receipt) MatchesPlugin(binding InvocationTarget) bool {
	return r.Source != nil && *r.Source == binding.Source && r.Operation == binding.Operation
}

// CommandError carries the verified evidence even when a synchronous call
// cannot return a value. Transport failures have no such evidence.
type CommandError struct {
	Evidence CommandLookup
	cause    error
}

func (e *CommandError) Error() string { return e.cause.Error() }
func (e *CommandError) Unwrap() error { return e.cause }

func (l CommandLookup) commandError(cause error) error {
	if cause == nil || cause == ErrInvalidResponse {
		return cause
	}
	return &CommandError{Evidence: l, cause: cause}
}

func (r Receipt) FailureDecision(failure Failure) (*CommandDecision, error) {
	if failure == nil {
		return nil, ErrInvalidResponse
	}
	decision := &CommandDecision{Receipt: r}
	switch {
	case errors.Is(failure, ErrCommandProcessing):
		decision.State = DecisionPending
	case errors.Is(failure, ErrDispatchUnconfirmed):
		decision.State = DecisionUnconfirmed
		decision.Failure = new(failure.Problem())
	case errors.Is(failure, ErrPluginRefused), errors.Is(failure, ErrOutcomeUnknown), r.Source == nil:
		decision.State = DecisionFailed
		decision.Failure = new(failure.Problem())
	default:
		return nil, failure
	}
	return decision, nil
}

func (d CommandDecision) commandError(cause error) error {
	lookup := CommandLookup{Key: d.Receipt.Key, State: LookupAccepted, Outcome: d.State, Receipt: &d.Receipt, Decision: &d, Body: &CommandBody{State: BodyIncluded}}
	return lookup.commandError(cause)
}

func (l CommandLookup) unavailable() error {
	switch l.Outcome {
	case DecisionPending:
		return l.commandError(ErrCommandProcessing)
	case DecisionDone, DecisionFailed:
		return l.commandError(ErrResultUnavailable)
	default:
		return l.commandError(ErrDispatchUnconfirmed)
	}
}

func (d CommandDecision) PluginOutput(binding InvocationTarget) (*PluginOutput, error) {
	if !d.Receipt.MatchesPlugin(binding) {
		return nil, ErrInvalidResponse
	}
	switch d.State {
	case DecisionFailed:
		failure := d.Failure
		if len(d.Value) != 0 || failure == nil {
			return nil, ErrInvalidResponse
		}
		if failure.Code == ProblemOutcomeUnknown {
			return nil, d.commandError(recordedRejection(*failure))
		}
		if failure.Code != PluginRefused || failure.Recovery != RecoverReview {
			return nil, ErrInvalidResponse
		}
		if failure.Plugin == nil {
			return nil, d.commandError(ErrPluginRefused)
		}
		if failure.Plugin.Source != binding.Source || failure.Plugin.Operation != binding.Operation || failure.Plugin.Code == "" {
			return nil, ErrInvalidResponse
		}
		return nil, d.commandError(ProviderRefusal(*failure.Plugin))
	case DecisionRetired:
		return nil, d.commandError(WithRegistration(ProjectError(ErrCommandRetired), true))
	case DecisionPending:
		if len(d.Value) != 0 || d.Failure != nil {
			return nil, ErrInvalidResponse
		}
		return nil, d.commandError(ErrCommandProcessing)
	case DecisionUnconfirmed:
		if len(d.Value) != 0 || d.Failure == nil {
			return nil, ErrInvalidResponse
		}
		return nil, d.commandError(ErrDispatchUnconfirmed)
	case DecisionDone:
		var result PluginOutput
		if d.Failure != nil || DecodeResponse(d.Value, &result) != nil {
			return nil, ErrInvalidResponse
		}
		return &result, nil
	default:
		return nil, ErrInvalidResponse
	}
}

func (r Receipt) Matches(scope, method, key string, binding *InvocationTarget) bool {
	if scope == "" || key == "" || method == "" || r.Scope != scope || r.Key != key || r.Method != method || r.RequestID == "" {
		return false
	}
	if binding != nil {
		return r.MatchesPlugin(*binding)
	}
	return r.Source == nil && r.Operation == ""
}

// Final reports that the command has ended, although its result may no longer
// be available.
func (l CommandLookup) Final() bool {
	switch l.State {
	case LookupRejected, LookupRetired, LookupExpired:
		return true
	case LookupAccepted:
		return l.Outcome == DecisionDone || l.Outcome == DecisionFailed || l.Outcome == DecisionRetired
	default:
		return false
	}
}

// Settled reports that the lookup proves the end of this very command.
func (l CommandLookup) Settled(scope, method, key string, binding *InvocationTarget) bool {
	return l.Final() && !errors.Is(l.verify(scope, method, key, binding), ErrInvalidResponse)
}

func (l CommandLookup) verify(scope, method, key string, binding *InvocationTarget) error {
	receipt := l.Receipt
	if l.Key != key || key == "" || receipt != nil && !receipt.Matches(scope, method, key, binding) {
		return ErrInvalidResponse
	}
	switch l.State {
	case LookupRejected:
		if receipt == nil || l.Rejection == nil {
			return ErrInvalidResponse
		}
		return l.commandError(recordedRejection(*l.Rejection))
	case LookupRetired:
		if l.Retirement == nil || l.Retirement.Key != key {
			return ErrInvalidResponse
		}
		return l.commandError(WithRegistration(ProjectError(ErrCommandRetired), true))
	case LookupProcessing:
		return l.commandError(ErrCommandProcessing)
	case LookupAbsent, LookupExpired:
		return l.commandError(ErrDispatchUnconfirmed)
	case LookupAccepted:
		if receipt == nil || l.Body == nil || l.Outcome == "" || (l.Body.State == BodyIncluded) != (l.Decision != nil) {
			return ErrInvalidResponse
		}
		if decision := l.Decision; decision != nil && (l.Outcome != decision.State || !receipt.Equal(decision.Receipt)) {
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

func (l CommandLookup) PluginOutput(scope, method, key string, binding InvocationTarget) (*PluginOutput, error) {
	if err := l.verify(scope, method, key, &binding); err != nil {
		return nil, err
	}
	if l.Decision == nil {
		return nil, l.unavailable()
	}
	return l.Decision.PluginOutput(binding)
}

// Result decodes only a non-plugin decision that proves this exact
// command. A missing body must never be treated as a missing command.
func (l CommandLookup) Result[T any](scope, method, key string) (*T, error) {
	if err := l.verify(scope, method, key, nil); err != nil {
		return nil, err
	}
	decision := l.Decision
	if decision == nil {
		return nil, l.unavailable()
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
func (d CommandDecision) ResultValue() (jsontext.Value, error) {
	if d.Receipt.Source != nil || d.Receipt.Operation != "" {
		return nil, ErrInvalidResponse
	}
	switch d.State {
	case DecisionFailed:
		if d.Failure == nil || len(d.Value) != 0 {
			return nil, ErrInvalidResponse
		}
		return nil, d.commandError(recordedRejection(*d.Failure))
	case DecisionPending:
		if d.Failure == nil && len(d.Value) == 0 {
			return nil, d.commandError(ErrCommandProcessing)
		}
	case DecisionUnconfirmed:
		if len(d.Value) == 0 && d.Failure != nil {
			return nil, d.commandError(ErrDispatchUnconfirmed)
		}
	case DecisionRetired:
		if d.Failure == nil && len(d.Value) == 0 {
			return nil, d.commandError(WithRegistration(ProjectError(ErrCommandRetired), true))
		}
	case DecisionDone:
		if d.Failure == nil && len(d.Value) != 0 {
			return d.Value, nil
		}
	}
	return nil, ErrInvalidResponse
}
