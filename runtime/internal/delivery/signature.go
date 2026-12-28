package delivery

import (
	json "encoding/json/v2"
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
)

type signature struct {
	Params, Result, Event reflect.Type
	ResultNullable        bool
	declare               func(frame.MethodConfig) (frame.Method, error)
}

func unary[P, R any]() signature {
	return signature{Params: reflect.TypeFor[P](), Result: reflect.TypeFor[R](), declare: frame.NewMethod[P, R]}
}

func nullable[P, R any]() signature {
	return signature{
		Params: reflect.TypeFor[P](), Result: reflect.TypeFor[*R](), ResultNullable: true,
		declare: frame.NewMethod[P, nullableResult[R]],
	}
}

func stream[P, A, E any]() signature {
	return signature{
		Params: reflect.TypeFor[P](), Result: reflect.TypeFor[A](), Event: reflect.TypeFor[E](),
		declare: frame.NewStreamingMethod[P, protocol.RuntimeStreamPart[*A, *E], struct{}],
	}
}

// A pointer result usually cannot be null. Frame needs an explicit model
// for queries where null is an answer.
type nullableResult[T any] struct{ value *T }

func (n nullableResult[T]) MarshalJSON() ([]byte, error)     { return json.Marshal(n.value) }
func (n *nullableResult[T]) UnmarshalJSON(data []byte) error { return json.Unmarshal(data, &n.value) }
func (nullableResult[T]) JSONSchemaModel() any               { return new(T) }

func (s signature) Kind() MethodKind {
	if s.Event != nil {
		return KindStream
	}
	return kindUnary
}

func (s signature) ReturnsValue() bool { return s.Result != reflect.TypeFor[struct{}]() }

func (m MethodMeta) FrameMethod() (frame.Method, error) {
	kind := frame.Query
	if m.RequiresCommand() {
		kind = frame.Command
	}
	return m.declare(frame.MethodConfig{Name: m.Name.String(), Kind: kind})
}
