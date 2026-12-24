package plugin

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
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

// Receipt carries the original EncodeReply envelope. Without a reply nobody has
// learned how the command ended.
type Receipt struct {
	Reply jsontext.Value `json:"reply,omitzero"`
}

func (r Receipt) HasReply() bool { return len(r.Reply) != 0 }

// ReceiptReader reads what the backend retains of a command. It reports false
// for a command the backend never admitted.
type ReceiptReader func(context.Context, ReceiptRequest) (receipt Receipt, admitted bool, err error)

var receiptMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReceiptRequest, Receipt], frame.MethodConfig{Name: "get", Kind: frame.Query, Description: "Read the retained reply of a command whose answer was lost."})

func ReceiptMethod() (frame.TypedMethod[ReceiptRequest, Receipt], error) { return receiptMethod() }

func ReceiptsCapability() (frame.Capability, error) { return receiptsCapability() }

var receiptsCapability = sync.OnceValues(func() (frame.Capability, error) {
	method, err := ReceiptMethod()
	if err != nil {
		return frame.Capability{}, err
	}
	return frame.NewCapability(ReceiptsReference, method.Method())
})

// InvalidInputCode refuses input the contract schema admits but the owner rejects.
const InvalidInputCode = "invalid_input"

// Classifier names the business refusals of one owner. Every unclassified
// failure leaves the outcome unknown.
type Classifier func(err error) (code string, refused bool)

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

// Unconfirmed ends a command whose owner was answered without learning whether
// the command took effect. A typed caller keeps an unknown outcome, while the
// model reads the message and decides what to check.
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

// EncodeReply retains how a command ended. Any failure other than a refusal or
// an Unconfirmed names no end, so it is returned instead of retained.
func EncodeReply[T any](value T, err error, classify Classifier) (EncodedReply[T], error) {
	envelope := replyEnvelope[*T]{Value: &value}
	if unconfirmed, ended := errors.AsType[*Unconfirmed](err); ended {
		envelope = replyEnvelope[*T]{Unconfirmed: unconfirmed}
	} else if err != nil {
		refusal, refused := frame.RefusalOf(Refuse(err, classify))
		if !refused {
			return EncodedReply[T]{}, err
		}
		envelope = replyEnvelope[*T]{Failure: refusal}
	}
	document, err := framevalue.EncodeJSON(envelope)
	if err != nil {
		return EncodedReply[T]{}, errors.Join(frame.ErrOutcomeUnknown, err)
	}
	reply := EncodedReply[T]{document: document}
	// A custom codec may emit a value its own reader cannot recover.
	if envelope.Value != nil {
		if _, err := reply.Decode(); err != nil {
			return EncodedReply[T]{}, err
		}
	}
	return reply, nil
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
