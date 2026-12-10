package protocol

import (
	json "encoding/json/v2"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"
)

const RuntimeCapabilityReference = "io.github.tangerg.flame/runtime"

// RuntimeStreamPart carries one streaming operation over Frame: the
// acknowledgement first, then each event. Ending the call never cancels
// accepted work.
type RuntimeStreamPart[A, E any] struct {
	Acknowledgement *A `json:"acknowledgement,omitzero"`
	Event           *E `json:"event,omitzero"`
}

// runtimeNullable publishes a result that may be null; Frame derives schemas
// from Go types, and a plain pointer does not admit null.
type runtimeNullable[T any] struct{ value *T }

func (n runtimeNullable[T]) MarshalJSON() ([]byte, error) { return json.Marshal(n.value) }
func (n *runtimeNullable[T]) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &n.value)
}
func (runtimeNullable[T]) JSONSchemaModel() any { return new(T) }

func unaryRuntimeMethod[P, R any](name string, kind frame.MethodKind) func() (*frame.Method, error) {
	return func() (*frame.Method, error) {
		return frame.NewMethod[P, R](frame.MethodConfig{Name: name, Kind: kind})
	}
}

func streamingRuntimeMethod[P, A, E any](name string, kind frame.MethodKind) func() (*frame.Method, error) {
	return func() (*frame.Method, error) {
		return frame.NewStreamingMethod[P, RuntimeStreamPart[A, E], struct{}](frame.MethodConfig{Name: name, Kind: kind})
	}
}

var runtimeCapability = sync.OnceValues(func() (*frame.Capability, error) {
	descriptors := make([]frame.MethodDescriptor, 0, len(runtimeMethods))
	for _, define := range runtimeMethods {
		method, err := define()
		if err != nil {
			return nil, err
		}
		descriptors = append(descriptors, method.Descriptor())
	}
	return frame.NewCapability(RuntimeCapabilityReference, descriptors...)
})

// RuntimeCapability is the Runtime Protocol an installed backend imports.
func RuntimeCapability() (*frame.Capability, error) { return runtimeCapability() }
