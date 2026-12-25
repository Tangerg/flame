package modelcall

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
)

type Kind string

const (
	Chat      Kind = "chat"
	Embedding Kind = "embedding"
)

func (Kind) Values() []Kind { return []Kind{Chat, Embedding} }

func (k Kind) Validate() error {
	if !slices.Contains(k.Values(), k) {
		return fmt.Errorf("modelcall: unknown kind %q", k)
	}
	return nil
}

const MaximumIDCharacters = 256

func ValidateID(value string) error {
	return identity.ValidateURISafeASCII(value, MaximumIDCharacters)
}

// Call is one request to a model. It carries the ID of the operation that makes
// it, so no operation can reach a model twice.
type Call struct {
	ID        string
	Kind      Kind
	Use       flamemodel.Use
	Origin    framecall.Origin
	Selection flamemodel.Selection
	SessionID identity.SessionID
	RunID     identity.RunID
	StartedAt time.Time
}

func (c Call) Validate() error {
	if err := ValidateID(c.ID); err != nil {
		return fmt.Errorf("modelcall: ID: %w", err)
	}
	if err := c.Kind.Validate(); err != nil {
		return err
	}
	if err := c.Use.Validate(); err != nil {
		return err
	}
	if err := extension.ValidateOrigin(c.Origin); err != nil {
		return err
	}
	if err := c.Selection.ValidateExact(); err != nil {
		return err
	}
	if c.SessionID.IsZero() && !c.RunID.IsZero() {
		return errors.New("modelcall: a Run's call needs its Session")
	}
	if c.StartedAt.IsZero() {
		return errors.New("modelcall: start time is required")
	}
	return instant.Validate(c.StartedAt)
}

// Request is what was sent, independent of the buffers its sender reuses.
type Request struct {
	kind     Kind
	document framevalue.JSON
}

func ChatRequest(request *chat.Request) (Request, error) { return captureRequest(Chat, request) }

func EmbeddingRequest(request *embedding.Request) (Request, error) {
	return captureRequest(Embedding, request)
}

func captureRequest[R validated](kind Kind, request R) (Request, error) {
	document, err := capture(request)
	if err != nil {
		return Request{}, err
	}
	return Request{kind: kind, document: document}, nil
}

func (r Request) Kind() Kind            { return r.kind }
func (r Request) JSON() framevalue.JSON { return r.document }

// Response is what a model answered.
type Response struct {
	document    framevalue.JSON
	servedModel string
	usage       *chat.Usage
}

func ChatResponse(response *chat.Response) (Response, error) {
	document, err := capture(response)
	if err != nil {
		return Response{}, err
	}
	captured := Response{document: document}
	if metadata := response.Metadata; metadata != nil {
		captured.servedModel = metadata.Model
		if metadata.Usage != nil {
			captured.usage = new(metadata.Usage.Clone())
		}
	}
	return captured, nil
}

func EmbeddingResponse(response *embedding.Response) (Response, error) {
	document, err := capture(response)
	if err != nil {
		return Response{}, err
	}
	captured := Response{document: document}
	if metadata := response.Metadata; metadata != nil {
		captured.servedModel = metadata.Model
		if metadata.Usage != nil {
			captured.usage = &chat.Usage{InputTokens: metadata.Usage.InputTokens}
		}
	}
	return captured, nil
}

func (r Response) ServedModel() string { return r.servedModel }
func (r Response) Usage() *chat.Usage  { return r.usage }

// Exchange is what a call sent and what came back. It belongs to the history of
// its Session and goes with it; the Record stays.
type Exchange struct {
	Request  framevalue.JSON
	Response framevalue.JSON
}

type validated interface{ Validate() error }

func capture[V validated](value V) (framevalue.JSON, error) {
	if err := value.Validate(); err != nil {
		return framevalue.JSON{}, err
	}
	return framevalue.EncodeJSON(value)
}
