package plugin

import (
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

// Target is a host that a package was built for.
type Target struct {
	OS   string
	Arch string
}

// Backend is the process that a plugin runs. It serves everything that the
// plugin contributes, and the plugin's settings are its environment.
type Backend struct {
	Runtime BackendRuntime
	Entry   string
	Args    []string
	// OnDemand starts the process with its first use.
	OnDemand bool
	// Targets come from the release inventory. An authored declaration has none.
	Targets []Target
}

func (b Backend) RunsOn(host Target) bool { return slices.Contains(b.Targets, host) }

func (b Backend) clone() Backend {
	b.Args = slices.Clone(b.Args)
	b.Targets = slices.Clone(b.Targets)
	return b
}

func (b Backend) validate() error {
	if !ValidResourcePath(b.Entry) {
		return fmt.Errorf("%w: backend entry must be a package resource", ErrInvalid)
	}
	switch b.Runtime {
	case Native:
		if err := mcpserver.ValidateArguments(b.Args); err != nil {
			return fmt.Errorf("%w: backend arguments: %w", ErrInvalid, err)
		}
	case Node:
		if !strings.HasSuffix(b.Entry, ".mjs") || b.Args != nil {
			return fmt.Errorf("%w: managed node backend requires one ESM entry without arguments", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: unknown backend runtime %q", ErrInvalid, b.Runtime)
	}
	return nil
}

func (r Release) Backend() (Backend, bool) {
	if r.declaration.Backend == nil {
		return Backend{}, false
	}
	return r.declaration.Backend.clone(), true
}

func (b *Builder) AdmitBackend(backend Backend) error {
	if b.declaration.Backend != nil {
		return refuse(DiagnosticInvalidDeclaration, "a plugin has one backend")
	}
	if err := backend.validate(); err != nil {
		return &Refusal{Code: DiagnosticInvalidDeclaration, cause: err}
	}
	b.declaration.Backend = new(backend.clone())
	return nil
}

// Environment holds what the plugin's settings pass to its backend.
func (i Installation) Environment(release Release) (map[string]string, error) {
	if err := i.bound(release); err != nil {
		return nil, err
	}
	env := make(map[string]string)
	for _, input := range release.declaration.Inputs {
		if value, configured := i.record.Values[input.ID]; configured {
			env[input.Key] = value
		}
	}
	return env, nil
}
