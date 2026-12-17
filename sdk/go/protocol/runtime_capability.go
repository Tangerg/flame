package protocol

import (
	json "encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"
)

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

func unaryRuntimeMethod[P, R any](name string, kind frame.MethodKind) func() (frame.Method, error) {
	return func() (frame.Method, error) {
		return frame.NewMethod[P, R](frame.MethodConfig{Name: name, Kind: kind})
	}
}

func streamingRuntimeMethod[P, A, E any](name string, kind frame.MethodKind) func() (frame.Method, error) {
	return func() (frame.Method, error) {
		return frame.NewStreamingMethod[P, RuntimeStreamPart[A, E], struct{}](frame.MethodConfig{Name: name, Kind: kind})
	}
}

// Frame admits each descriptor independently. A method's public namespace
// determines its import, so adding a method never moves an unrelated one.
var runtimeCapabilities = sync.OnceValues(func() (map[string]frame.Capability, error) {
	groups := make(map[string][]frame.Method)
	for _, define := range runtimeMethods {
		method, err := define()
		if err != nil {
			return nil, err
		}
		namespace, _, ok := strings.Cut(method.Name(), ".")
		if !ok || namespace == "" {
			return nil, fmt.Errorf("runtime method %q requires a namespace", method.Name())
		}
		slot := "runtime." + namespace
		groups[slot] = append(groups[slot], method)
	}
	imports := make(map[string]frame.Capability, len(groups))
	for _, slot := range slices.Sorted(maps.Keys(groups)) {
		capability, err := frame.NewCapability("io.github.tangerg.flame/"+slot, groups[slot]...)
		if err != nil {
			return nil, fmt.Errorf("runtime import %q: %w", slot, err)
		}
		imports[slot] = capability
	}
	return imports, nil
})

// RuntimeCapabilities returns the installed backend's import slots and contracts.
func RuntimeCapabilities() (map[string]frame.Capability, error) {
	imports, err := runtimeCapabilities()
	return maps.Clone(imports), err
}
