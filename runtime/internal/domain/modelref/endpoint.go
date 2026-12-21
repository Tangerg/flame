package modelref

import (
	json "encoding/json/v2"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
)

type EndpointKind string

const (
	EndpointChat      EndpointKind = "chat"
	EndpointEmbedding EndpointKind = "embedding"
)

func (k EndpointKind) Validate() error {
	switch k {
	case EndpointChat, EndpointEmbedding:
		return nil
	default:
		return errors.New("modelref: unknown endpoint kind")
	}
}

// The journal owns the request as it was sent, even if the SDK caller reuses its buffers.
type EndpointRequest struct {
	kind     EndpointKind
	document framevalue.JSON
}

func CaptureChatRequest(request *chat.Request) (EndpointRequest, error) {
	return captureEndpointRequest(EndpointChat, request)
}

func CaptureEmbeddingRequest(request *embedding.Request) (EndpointRequest, error) {
	return captureEndpointRequest(EndpointEmbedding, request)
}

func captureEndpointRequest(kind EndpointKind, request interface{ Validate() error }) (EndpointRequest, error) {
	if err := request.Validate(); err != nil {
		return EndpointRequest{}, err
	}
	data, err := json.Marshal(request, json.FormatNilSliceAsNull(true), json.FormatNilMapAsNull(true))
	if err != nil {
		return EndpointRequest{}, err
	}
	document, err := framevalue.ParseJSON(data)
	if err != nil {
		return EndpointRequest{}, err
	}
	return EndpointRequest{kind: kind, document: document}, nil
}

func RestoreEndpointRequest(kind EndpointKind, document framevalue.JSON) (EndpointRequest, error) {
	var request interface{ Validate() error }
	switch kind {
	case EndpointChat:
		request = new(chat.Request)
	case EndpointEmbedding:
		request = new(embedding.Request)
	default:
		return EndpointRequest{}, kind.Validate()
	}
	if err := json.Unmarshal(document.Bytes(), request, json.RejectUnknownMembers(true)); err != nil {
		return EndpointRequest{}, err
	}
	if err := request.Validate(); err != nil {
		return EndpointRequest{}, err
	}
	return EndpointRequest{kind: kind, document: document}, nil
}

func (r EndpointRequest) JSON() framevalue.JSON { return r.document }

type EndpointResponse interface {
	Kind() EndpointKind
	validate() error
	reportedUsage() *chat.Usage
	servedModel() string
}

type ChatEndpointResponse struct{ Chat *chat.Response }

var errNullEndpointResponse = errors.New("modelref: null endpoint response")

type EmbeddingEndpointResponse struct{ Embedding *embedding.Response }

func (ChatEndpointResponse) Kind() EndpointKind      { return EndpointChat }
func (EmbeddingEndpointResponse) Kind() EndpointKind { return EndpointEmbedding }

func (r ChatEndpointResponse) validate() error {
	if r.Chat == nil {
		return errNullEndpointResponse
	}
	return r.Chat.Validate()
}

func (r EmbeddingEndpointResponse) validate() error {
	if r.Embedding == nil {
		return errNullEndpointResponse
	}
	return r.Embedding.Validate()
}

func (r ChatEndpointResponse) reportedUsage() *chat.Usage {
	if r.Chat == nil || r.Chat.Metadata == nil {
		return nil
	}
	return r.Chat.Metadata.Usage
}

func (r EmbeddingEndpointResponse) reportedUsage() *chat.Usage {
	return embeddingReportedUsage(r.Embedding)
}

func (r ChatEndpointResponse) servedModel() string {
	if r.Chat == nil || r.Chat.Metadata == nil {
		return ""
	}
	return r.Chat.Metadata.Model
}

func (r EmbeddingEndpointResponse) servedModel() string {
	if r.Embedding == nil || r.Embedding.Metadata == nil {
		return ""
	}
	return r.Embedding.Metadata.Model
}

type EndpointInvocation struct {
	ID        string
	Caller    framecall.Invocation
	Provider  string
	Model     string
	SessionID identity.SessionID
	Request   EndpointRequest
	StartedAt time.Time
}

func (i EndpointInvocation) Kind() EndpointKind { return i.Request.kind }

const MaximumInvocationIDCharacters = 256

const endpointIDPrefix = "endpoint_"

func NewEndpointID(entropy string) string { return endpointIDPrefix + entropy }

func ValidateInvocationID(value string) error {
	return identity.ValidateURISafeASCII(value, MaximumInvocationIDCharacters)
}

func (i EndpointInvocation) Validate() error {
	if err := ValidateInvocationID(i.ID); err != nil {
		return err
	}
	if err := extension.ValidateInvocation(i.Caller); err != nil {
		return err
	}
	if i.Caller.Target.Scope != extension.ScopeCall || i.Caller.Target.Reference != i.Caller.ID || i.Caller.ID == i.ID || i.StartedAt.IsZero() {
		return errors.New("modelref: endpoint invocation requires a distinct calling model operation")
	}
	selection, err := flamemodel.New(i.Provider, i.Model)
	if err != nil {
		return err
	}
	if err := selection.ValidateExact(); err != nil {
		return err
	}
	return i.Request.document.Validate()
}

type InvocationState string

const (
	InvocationStarted   InvocationState = "started"
	InvocationCompleted InvocationState = "completed"
	InvocationFailed    InvocationState = "failed"
	InvocationUnknown   InvocationState = "unknown"
)

type EndpointEvidenceRule struct {
	State            InvocationState
	Response         bool
	ResponseOptional bool
	Failure          bool
	Settled          bool
}

func EndpointEvidenceRules() []EndpointEvidenceRule {
	return []EndpointEvidenceRule{
		{State: InvocationStarted},
		{State: InvocationCompleted, Response: true, Settled: true},
		{State: InvocationFailed, Response: true, ResponseOptional: true, Failure: true, Settled: true},
		{State: InvocationUnknown, Failure: true, Settled: true},
	}
}

func (InvocationState) Values() []InvocationState {
	rules := EndpointEvidenceRules()
	values := make([]InvocationState, len(rules))
	for i, rule := range rules {
		values[i] = rule.State
	}
	return values
}

func (s InvocationState) rule() (EndpointEvidenceRule, error) {
	for _, rule := range EndpointEvidenceRules() {
		if rule.State == s {
			return rule, nil
		}
	}
	return EndpointEvidenceRule{}, errors.New("modelref: unknown endpoint state")
}

func (s InvocationState) Validate() error       { _, err := s.rule(); return err }
func (s InvocationState) CanHaveResponse() bool { rule, _ := s.rule(); return rule.Response }
func (s InvocationState) Settled() bool         { rule, _ := s.rule(); return rule.Settled }

type EndpointOutcome struct {
	ConfirmedFailure bool
	Cost             accounting.Cost
	Response         EndpointResponse
	FinishedAt       time.Time
	Failure          string
}

func (o EndpointOutcome) State(invocation EndpointInvocation) (InvocationState, error) {
	if err := invocation.Validate(); err != nil {
		return "", err
	}
	known := o.Response != nil
	if known {
		switch o.Response.(type) {
		case ChatEndpointResponse, EmbeddingEndpointResponse:
		default:
			return "", errors.New("modelref: endpoint response must be a value variant")
		}
		if o.Response.Kind() != invocation.Kind() {
			return "", errors.New("modelref: endpoint response belongs to another request kind")
		}
		if err := o.Response.validate(); err != nil {
			return "", err
		}
	}
	state := InvocationUnknown
	if o.ConfirmedFailure {
		state = InvocationFailed
	}
	if known {
		state = InvocationCompleted
		if o.Failure != "" {
			state = InvocationFailed
		}
	}
	if err := validateEndpointEvidence(state, known, o.Failure, invocation.StartedAt, o.FinishedAt); err != nil {
		return "", err
	}
	if err := validateEndpointPrice(o.Cost, o.reportedUsage()); err != nil {
		return "", err
	}
	return state, nil
}

func (o EndpointOutcome) reportedUsage() *chat.Usage {
	if o.Response == nil {
		return nil
	}
	return o.Response.reportedUsage()
}

func embeddingReportedUsage(response *embedding.Response) *chat.Usage {
	if response == nil || response.Metadata == nil || response.Metadata.Usage == nil {
		return nil
	}
	return &chat.Usage{InputTokens: response.Metadata.Usage.InputTokens}
}

type EndpointRecord struct {
	ProjectID    identity.ProjectID
	Cost         accounting.Cost
	RunID        identity.RunID
	SegmentID    identity.SegmentID
	Invocation   EndpointInvocation
	State        InvocationState
	Failure      string
	FinishedAt   time.Time
	ResponseJSON framevalue.JSON
}

type EndpointObservation struct {
	record        EndpointRecord
	response      *chat.Response
	servedModel   string
	reportedUsage *chat.Usage
}

func (o EndpointObservation) withResponse(response EndpointResponse) EndpointObservation {
	if response != nil {
		if model := response.servedModel(); model != "" {
			o.servedModel = model
		}
		o.reportedUsage = response.reportedUsage()
		if chatResponse, ok := response.(ChatEndpointResponse); ok {
			o.response = chatResponse.Chat
		}
	}
	return o
}

func (o EndpointOutcome) Usage(invocation EndpointInvocation) (EndpointUsage, error) {
	state, err := o.State(invocation)
	if err != nil {
		return EndpointUsage{}, err
	}
	observation := EndpointObservation{record: EndpointRecord{Invocation: invocation, State: state, Cost: o.Cost}, servedModel: invocation.Model}
	return observation.withResponse(o.Response).Usage()
}

func (o EndpointObservation) withKnownResponse() (EndpointObservation, error) {
	raw := o.record.ResponseJSON.Bytes()
	switch o.record.Invocation.Kind() {
	case EndpointChat:
		response, err := decodeEndpointResponse[chat.Response](raw)
		if err != nil {
			return EndpointObservation{}, err
		}
		return o.withResponse(ChatEndpointResponse{Chat: response}), nil
	case EndpointEmbedding:
		response, err := decodeEndpointResponse[embedding.Response](raw)
		if err != nil {
			return EndpointObservation{}, err
		}
		return o.withResponse(EmbeddingEndpointResponse{Embedding: response}), nil
	default:
		return EndpointObservation{}, errors.New("modelref: unknown endpoint kind")
	}
}

func decodeEndpointResponse[R any, P interface {
	*R
	Validate() error
}](raw []byte) (*R, error) {
	var response *R
	if err := json.Unmarshal(raw, &response, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errNullEndpointResponse
	}
	return response, P(response).Validate()
}

func RestoreEndpointObservation(record EndpointRecord) (EndpointObservation, error) {
	var zero EndpointObservation
	if err := record.Invocation.Validate(); err != nil {
		return zero, err
	}
	if (record.RunID.IsZero()) != record.SegmentID.IsZero() {
		return zero, errors.New("modelref: endpoint execution association is incomplete")
	}
	if !record.RunID.IsZero() {
		if record.Invocation.SessionID.IsZero() {
			return zero, errors.New("modelref: endpoint run has no session")
		}
		if err := record.RunID.Validate(); err != nil {
			return zero, err
		}
	}
	known := record.ResponseJSON.String() != ""
	if err := validateEndpointEvidence(record.State, known, record.Failure, record.Invocation.StartedAt, record.FinishedAt); err != nil {
		return zero, err
	}
	observation := EndpointObservation{record: record, servedModel: record.Invocation.Model}
	if known {
		var err error
		observation, err = observation.withKnownResponse()
		if err != nil {
			return zero, err
		}
	}
	if err := validateEndpointPrice(record.Cost, observation.reportedUsage); err != nil {
		return zero, err
	}
	return observation, nil
}

func validateEndpointEvidence(state InvocationState, response bool, failure string, startedAt, finishedAt time.Time) error {
	rule, err := state.rule()
	if err != nil {
		return err
	}
	if startedAt.IsZero() {
		return errors.New("modelref: endpoint admission time is required")
	}
	if err := instant.Validate(startedAt); err != nil {
		return err
	}
	if !rule.Settled {
		if !finishedAt.IsZero() || response != rule.Response || (failure != "") != rule.Failure {
			return errors.New("modelref: started endpoint carries completion")
		}
		return nil
	}
	if finishedAt.IsZero() || finishedAt.Before(startedAt) {
		return errors.New("modelref: endpoint completion time is invalid")
	}
	if err := instant.Validate(finishedAt); err != nil {
		return err
	}
	if rule.Response != response && !rule.ResponseOptional {
		return errors.New("modelref: endpoint response differs from its state")
	}
	if rule.Failure != (failure != "") {
		return errors.New("modelref: endpoint failure differs from its state")
	}
	return nil
}

func validateEndpointPrice(cost accounting.Cost, usage *chat.Usage) error {
	if _, priced := cost.USD(); priced && usage == nil {
		return errors.New("modelref: endpoint price has no reported usage")
	}
	return nil
}

func (o EndpointObservation) Validate() error            { return o.record.State.Validate() }
func (o EndpointObservation) State() InvocationState     { return o.record.State }
func (o EndpointObservation) HasResponse() bool          { return o.record.ResponseJSON.String() != "" }
func (o EndpointObservation) Open() bool                 { return o.record.State == InvocationStarted }
func (o EndpointObservation) Snapshot() EndpointRecord   { return o.record }
func (o EndpointObservation) Response() *chat.Response   { return o.response.Clone() }
func (o EndpointObservation) ServedModel() string        { return o.servedModel }
func (o EndpointObservation) ReportedUsage() *chat.Usage { return cloneEndpointUsage(o.reportedUsage) }
func (o EndpointObservation) CallerID() string           { return o.record.Invocation.Caller.ID }
func (o EndpointObservation) HasChatResponse() bool      { return o.response != nil }

type EndpointUsage struct {
	ProjectID identity.ProjectID
	CallerID  string
	ID        string
	Model     flamemodel.Selection
	State     InvocationState
	Origin    framecall.Origin
	SessionID identity.SessionID
	RunID     identity.RunID
	StartedAt time.Time
	Tokens    *accounting.Tokens
	Cost      accounting.Cost
}

func (o EndpointObservation) Usage() (EndpointUsage, error) {
	if err := o.Validate(); err != nil {
		return EndpointUsage{}, err
	}
	invocation := o.record.Invocation
	model, err := flamemodel.New(invocation.Provider, o.ServedModel())
	if err != nil {
		return EndpointUsage{}, err
	}
	usage := EndpointUsage{
		ID: invocation.ID, ProjectID: o.record.ProjectID, CallerID: invocation.Caller.ID, Model: model, State: o.State(), Origin: invocation.Caller.Origin,
		SessionID: invocation.SessionID, RunID: o.record.RunID, StartedAt: invocation.StartedAt,
		Cost: o.record.Cost,
	}
	if o.reportedUsage != nil {
		tokens, err := accounting.NewTokens(*o.reportedUsage)
		if err != nil {
			return EndpointUsage{}, err
		}
		usage.Tokens = &tokens
	}
	return usage, nil
}

func cloneEndpointUsage(usage *chat.Usage) *chat.Usage {
	if usage == nil {
		return nil
	}
	value := usage.Clone()
	return &value
}
