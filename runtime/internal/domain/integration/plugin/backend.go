package plugin

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
)

type BackendRuntime string

const (
	Native BackendRuntime = "native"
	Node   BackendRuntime = "node"
)

func (BackendRuntime) JSONSchemaEnum() []string { return []string{string(Native), string(Node)} }

// Backend is the process that a plugin runs. It serves everything that the
// plugin contributes, and the plugin's settings are its environment.
type Backend struct {
	Runtime BackendRuntime `json:"runtime"`
	Entry   string         `json:"entry"`
	Args    []string       `json:"args,omitzero"`
	// OnDemand starts the process with its first use.
	OnDemand bool `json:"onDemand,omitzero"`
}

func (b Backend) clone() Backend {
	b.Args = slices.Clone(b.Args)
	return b
}

func (b Backend) validate() error {
	if !ValidResourcePath(b.Entry) {
		return fmt.Errorf("the entry %q is no path in the package", b.Entry)
	}
	switch b.Runtime {
	case Native:
		return mcpserver.ValidateArguments(b.Args)
	case Node:
		if !strings.HasSuffix(b.Entry, ".mjs") || len(b.Args) != 0 {
			return errors.New("a node backend has an .mjs entry and no arguments")
		}
		return nil
	default:
		return fmt.Errorf("unknown runtime %q", b.Runtime)
	}
}

func (r Release) Backend() (Backend, bool) {
	if r.declaration.Backend == nil {
		return Backend{}, false
	}
	return r.declaration.Backend.clone(), true
}

// Environment holds what the plugin's settings pass to its backend.
func (i Installation) Environment(release Release) ([]string, error) {
	if err := i.bound(release); err != nil {
		return nil, err
	}
	var entries []string
	for _, input := range release.declaration.Inputs {
		if value, configured := i.record.Values[input.ID]; configured {
			entries = append(entries, input.Key+"="+value)
		}
	}
	return entries, nil
}
