package plugin

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"
	"sync"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/jsonschema"
	"github.com/samber/lo"
)

const ReceiptsReference = "io.github.tangerg.flame/receipts"

// CommandID is a Frame command identity a backend retains with its reply.
type CommandID string

func (id CommandID) Validate() error {
	if !frame.ValidCommandID(string(id)) {
		return errors.New("plugin: bounded command identity is required")
	}
	return nil
}

func (CommandID) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{MinLength: new(uint64(1)), MaxLength: new(uint64(frame.MaxCommandIDCharacters))}
}

type ReceiptRequest struct {
	ID          CommandID         `json:"id"`
	Method      string            `json:"method"`
	InputDigest framevalue.Digest `json:"inputDigest"`
}

func (r ReceiptRequest) Validate() error {
	if err := r.ID.Validate(); err != nil {
		return err
	}
	if !frame.ValidName(r.Method) {
		return errors.New("plugin: bounded receipt method identity is required")
	}
	if r.InputDigest.IsZero() {
		return errors.New("plugin: canonical receipt input digest is required")
	}
	return nil
}

func receiptOf(command frame.Invocation) ReceiptRequest {
	return ReceiptRequest{ID: CommandID(command.CommandID()), Method: command.Member(), InputDigest: command.Input().Digest()}
}

// Receipt states how a command ended, in the envelope of EncodeReply.
type Receipt struct {
	Reply jsontext.Value `json:"reply"`
}

// ReceiptStore keeps how the commands of one backend ended.
type ReceiptStore interface {
	// Read returns the reply of a command. It reports admitted as false for a
	// command the backend never admitted. The reply is empty while an admitted
	// command has no end.
	Read(ctx context.Context, request ReceiptRequest) (reply jsontext.Value, admitted bool, err error)
	// Refuse keeps the refusal of a command that the backend did not admit. An
	// admitted command keeps its own end.
	Refuse(ctx context.Context, command frame.Invocation, refusal *frame.Refusal) error
}

var (
	errNeverAdmitted = errors.New("the command ended before it took effect")
	errInterrupted   = &Unconfirmed{Message: "the command was interrupted and may have taken effect"}
)

// EndedReceipt states how a command ended that no longer runs, from what its
// store retains.
func EndedReceipt(reply jsontext.Value, admitted bool) (Receipt, error) {
	if len(reply) != 0 {
		return Receipt{Reply: reply}, nil
	}
	var end error = errInterrupted
	if !admitted {
		end = errNeverAdmitted
	}
	ended, err := EncodeReply(struct{}{}, end)
	return Receipt{Reply: ended.JSON().Bytes()}, err
}

var receiptMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReceiptRequest, Receipt], frame.MethodConfig{Name: "get", Kind: frame.Query, Description: "Read how a command ended whose answer was lost."})

func ReceiptMethod() (frame.TypedMethod[ReceiptRequest, Receipt], error) { return receiptMethod() }

func ReceiptsCapability() (frame.Capability, error) { return receiptsCapability() }

var receiptsCapability = sync.OnceValues(func() (frame.Capability, error) {
	method, err := ReceiptMethod()
	if err != nil {
		return frame.Capability{}, err
	}
	return frame.NewCapability(ReceiptsReference, method.Method())
})

const (
	// InvalidInputCode refuses input the contract schema admits but the owner rejects.
	InvalidInputCode = "invalid_input"
	// FailedCode ends a command that failed for a reason its owner does not classify.
	FailedCode = "failed"
)

// Classifier names the business refusals of one owner.
type Classifier func(err error) (code string, refused bool)

// Refuse turns frame.ErrConflict and the errors that classify names into a
// refusal, which tells the caller that the command changed nothing. It returns
// any other error as it is, and the outcome stays unknown.
func Refuse(err error, classify Classifier) error {
	cause := frame.RefusalCause(err)
	if cause == nil {
		return err
	}
	if _, refused := cause.(*frame.Refusal); refused {
		return err
	}
	code, refused := frame.ConflictCode, errors.Is(err, frame.ErrConflict)
	if !refused && classify != nil {
		code, refused = classify(err)
	}
	if !refused {
		return err
	}
	refusal := &frame.Refusal{Code: code, Message: err.Error()}
	if refusal.Validate() != nil {
		return errors.Join(err, errors.New("plugin: invalid business refusal"))
	}
	return refusal
}

// Failed ends a command that had no effect.
func Failed(err error) *frame.Refusal {
	if refusal, refused := frame.RefusalOf(err); refused {
		return refusal
	}
	return &frame.Refusal{Code: FailedCode, Message: strings.ToValidUTF8(err.Error(), "\uFFFD")}
}

// Unconfirmed ends a command whose owner cannot learn whether it took effect. A
// typed caller keeps an unknown outcome, while the model reads the message and
// decides what to check.
type Unconfirmed struct {
	Message string `json:"message"`
}

func (u *Unconfirmed) Error() string { return u.Message }

func (*Unconfirmed) Is(target error) bool { return target == frame.ErrOutcomeUnknown }

type replyEnvelope[T any] struct {
	Value       T              `json:"value,omitzero"`
	Failure     *frame.Refusal `json:"failure,omitzero"`
	Unconfirmed *Unconfirmed   `json:"unconfirmed,omitzero"`
}

// EncodedReply holds only the immutable envelope validated for T.
type EncodedReply[T any] struct {
	// Make explicit conversions between different result types illegal too.
	_        [0]*T
	document framevalue.JSON
}

func (r EncodedReply[T]) JSON() framevalue.JSON { return r.document }

func (r EncodedReply[T]) Decode() (T, error) { return DecodeReply[T](r.document.Bytes()) }

// EncodeReply retains how a command ended. An error that asserts
// frame.ErrOutcomeUnknown leaves its effect unconfirmed, and any other error
// ends it as failed.
func EncodeReply[T any](value T, end error) (EncodedReply[T], error) {
	document, err := framevalue.EncodeJSON(envelopeOf(&value, end))
	if err != nil {
		return EncodedReply[T]{}, errors.Join(frame.ErrOutcomeUnknown, err)
	}
	reply := EncodedReply[T]{document: document}
	// A custom codec may emit a value its own reader cannot recover.
	if end == nil {
		if _, err := reply.Decode(); err != nil {
			return EncodedReply[T]{}, err
		}
	}
	return reply, nil
}

func envelopeOf[T any](value *T, end error) replyEnvelope[*T] {
	if end == nil {
		return replyEnvelope[*T]{Value: value}
	}
	if unconfirmed, ended := errors.AsType[*Unconfirmed](end); ended {
		return replyEnvelope[*T]{Unconfirmed: unconfirmed}
	}
	if errors.Is(end, frame.ErrOutcomeUnknown) {
		return replyEnvelope[*T]{Unconfirmed: &Unconfirmed{Message: Failed(end).Message}}
	}
	return replyEnvelope[*T]{Failure: Failed(end)}
}

func DecodeReply[T any](data []byte) (T, error) {
	var zero T
	var decoded replyEnvelope[jsontext.Value]
	if err := framevalue.DecodeValue(data, &decoded, "plugin: reply"); err != nil {
		return zero, errors.Join(frame.ErrOutcomeUnknown, err)
	}
	if lo.Count([]bool{len(decoded.Value) != 0, decoded.Failure != nil, decoded.Unconfirmed != nil}, true) != 1 {
		return zero, fmt.Errorf("%w: plugin: reply requires exactly one end", frame.ErrOutcomeUnknown)
	}
	if decoded.Unconfirmed != nil {
		return zero, decoded.Unconfirmed
	}
	if decoded.Failure != nil {
		if err := decoded.Failure.Validate(); err != nil {
			return zero, fmt.Errorf("%w: plugin: invalid retained refusal: %w", frame.ErrOutcomeUnknown, err)
		}
		return zero, decoded.Failure
	}
	var result T
	if err := framevalue.DecodeValue(decoded.Value, &result, "plugin: reply value"); err != nil {
		return zero, errors.Join(frame.ErrOutcomeUnknown, err)
	}
	return result, nil
}
