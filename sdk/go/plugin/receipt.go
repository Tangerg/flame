package plugin

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"sync"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/jsonschema"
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

// Reply holds the encoded EncodeReply envelope of the original command.
type Receipt struct {
	Found bool           `json:"found"`
	Reply jsontext.Value `json:"reply,omitzero"`
}

type ReceiptReader func(context.Context, ReceiptRequest) (Receipt, error)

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
	if err == nil || errors.Is(err, frame.ErrOutcomeUnknown) {
		return err
	}
	if _, refused := frame.RefusalOf(err); refused {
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

type replyEnvelope[T any] struct {
	Value   *T             `json:"value,omitzero"`
	Failure *frame.Refusal `json:"failure,omitzero"`
}

// EncodeReply retains a settled outcome. Only a refusal is a definite failure;
// encoding any other failure would claim a possibly committed effect did not happen.
func EncodeReply[T any](value T, err error, classify Classifier) (framevalue.JSON, error) {
	if err != nil {
		refusal, refused := frame.RefusalOf(Refuse(err, classify))
		if !refused {
			return framevalue.JSON{}, err
		}
		return framevalue.EncodeJSON(replyEnvelope[T]{Failure: refusal})
	}
	return framevalue.EncodeJSON(replyEnvelope[T]{Value: &value})
}

func DecodeReply[T any](data []byte) (T, error) {
	var zero T
	var decoded struct {
		Value   jsontext.Value `json:"value"`
		Failure *frame.Refusal `json:"failure,omitzero"`
	}
	if err := json.Unmarshal(data, &decoded, json.RejectUnknownMembers(true)); err != nil {
		return zero, err
	}
	if (len(decoded.Value) == 0) == (decoded.Failure == nil) {
		return zero, errors.New("plugin: reply requires exactly one value or failure")
	}
	if decoded.Failure != nil {
		if err := decoded.Failure.Validate(); err != nil {
			return zero, fmt.Errorf("plugin: invalid retained refusal: %w", err)
		}
		return zero, decoded.Failure
	}
	return decodeReplyValue[T](decoded.Value)
}

func decodeReplyValue[T any](data jsontext.Value) (T, error) {
	var result T
	if string(data) == "null" {
		switch reflect.TypeFor[T]().Kind() {
		case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface:
		default:
			return result, errors.New("plugin: reply value is not nullable")
		}
	}
	if err := json.Unmarshal(data, &result, json.RejectUnknownMembers(true), framevalue.Numbers()); err != nil {
		var zero T
		return zero, err
	}
	return result, nil
}
