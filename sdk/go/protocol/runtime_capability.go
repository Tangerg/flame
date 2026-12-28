package protocol

import (
	"fmt"
	"maps"
	"sync"

	frame "github.com/Tangerg/frame/sdk/go"
)

// RuntimeStreamPart carries one streaming operation over Frame: the
// acknowledgement first, then each event. Ending the call never cancels
// accepted work.
type RuntimeStreamPart[A, E any] struct {
	Acknowledgement A `json:"acknowledgement,omitzero"`
	Event           E `json:"event,omitzero"`
}

// Generation derives the schemas from the registered Go signatures once.
// Each backend still admits the portable descriptors through Frame.
var runtimeCapabilities = sync.OnceValues(func() (map[string]frame.Capability, error) {
	imports := make(map[string]frame.Capability, len(runtimeDescriptors))
	for slot, descriptor := range runtimeDescriptors {
		capability, err := frame.ParseCapability([]byte(descriptor))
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
