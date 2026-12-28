package tool

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/identity"
)

const maximumModelNameBytes = 64

var (
	errInvalidRef       = errors.New("tool: invalid reference")
	modelNameExpression = regexp.MustCompile(fmt.Sprintf(`^[A-Za-z0-9_-]{1,%d}$`, maximumModelNameBytes))
	mcpNameExpression   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
)

func ValidModelName(name string) bool { return modelNameExpression.MatchString(name) }

func ModelNamePattern() string { return modelNameExpression.String() }

// Ref names a Tool as its source does.
type Ref struct {
	source Source
	name   string
}

func BuiltIn(name builtincontract.Name) (Ref, error) {
	if !name.Valid() {
		return Ref{}, fmt.Errorf("%w: unknown built-in %q", errInvalidRef, name)
	}
	return Ref{source: Source{kind: BuiltInKind}, name: string(name)}, nil
}

// Plugin names a Tool of an installed plugin. A plugin writes for the model, so
// that is also the name under which a model calls it.
func Plugin(installation identity.InstallationID, name string) (Ref, error) {
	if err := installation.Validate(); err != nil {
		return Ref{}, fmt.Errorf("%w: %w", errInvalidRef, err)
	}
	if !ValidModelName(name) {
		return Ref{}, fmt.Errorf("%w: tool name %q must match %s", errInvalidRef, name, modelNameExpression)
	}
	return Ref{source: Source{kind: PluginKind, plugin: installation}, name: name}, nil
}

func MCP(server mcpserver.Name, name string) (Ref, error) {
	if err := server.Validate(); err != nil {
		return Ref{}, fmt.Errorf("%w: %w", errInvalidRef, err)
	}
	if !mcpNameExpression.MatchString(name) {
		return Ref{}, fmt.Errorf("%w: tool name %q must match %s", errInvalidRef, name, mcpNameExpression)
	}
	return Ref{source: Source{kind: MCPKind, server: server}, name: name}, nil
}

func (r Ref) Source() Source { return r.source }

// Name is the name of the Tool at its source.
func (r Ref) Name() string { return r.name }

func (r Ref) BuiltIn() (name builtincontract.Name, ok bool) {
	if r.source.kind != BuiltInKind {
		return "", false
	}
	return builtincontract.Name(r.name), true
}

func (r Ref) IsBuiltIn(name builtincontract.Name) bool {
	return r.source.kind == BuiltInKind && r.name == string(name)
}

func (r Ref) IsFileEdit() bool {
	return r.IsBuiltIn(builtincontract.Edit) || r.IsBuiltIn(builtincontract.ApplyPatch)
}

// Restore reads back a Ref from the kind and the name of its source and its own
// name there.
func Restore(kind SourceKind, source, name string) (Ref, error) {
	switch kind {
	case BuiltInKind:
		if source != "" {
			return Ref{}, fmt.Errorf("%w: a built-in Tool has no source", errInvalidRef)
		}
		return BuiltIn(builtincontract.Name(name))
	case PluginKind:
		installation, err := identity.ParseInstallation(source)
		if err != nil {
			return Ref{}, fmt.Errorf("%w: plugin: %w", errInvalidRef, err)
		}
		return Plugin(installation, name)
	case MCPKind:
		server, err := mcpserver.ParseName(source)
		if err != nil {
			return Ref{}, fmt.Errorf("%w: server: %w", errInvalidRef, err)
		}
		return MCP(server, name)
	default:
		return Ref{}, fmt.Errorf("%w: unknown source kind %q", errInvalidRef, kind)
	}
}

func (r Ref) Validate() error {
	if r.source.kind == "" {
		return fmt.Errorf("%w: reference is unset", errInvalidRef)
	}
	return nil
}

// ModelName is the name under which a model calls the Tool when no other Tool
// claims it.
func (r Ref) ModelName() string {
	if r.source.kind != MCPKind {
		return r.name
	}
	raw := r.source.server.String() + "_" + r.name
	result := make([]byte, 0, min(len(raw), maximumModelNameBytes))
	for i := 0; i < len(raw) && i < maximumModelNameBytes; i++ {
		c := raw[i]
		if !modelNameByte(c) {
			c = '_'
		}
		result = append(result, c)
	}
	return string(result)
}

func modelNameByte(c byte) bool {
	letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	digit := c >= '0' && c <= '9'
	return letter || digit || c == '_' || c == '-'
}

func (r Ref) String() string {
	switch r.source.kind {
	case BuiltInKind:
		return string(r.source.kind) + ":" + r.name
	case PluginKind, MCPKind:
		return string(r.source.kind) + ":" + r.source.Name() + ":" + r.name
	default:
		return ""
	}
}

func ParseRef(text string) (Ref, error) {
	parts := strings.Split(text, ":")
	var r Ref
	var err error
	switch {
	case len(parts) == 2 && SourceKind(parts[0]) == BuiltInKind:
		r, err = Restore(BuiltInKind, "", parts[1])
	case len(parts) == 3:
		r, err = Restore(SourceKind(parts[0]), parts[1], parts[2])
	default:
		return Ref{}, fmt.Errorf("%w: unknown source kind", errInvalidRef)
	}
	if err != nil {
		return Ref{}, fmt.Errorf("tool: parse reference: %w", err)
	}
	if r.String() != text {
		return Ref{}, fmt.Errorf("%w: noncanonical spelling", errInvalidRef)
	}
	return r, nil
}

func (r Ref) MarshalText() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return []byte(r.String()), nil
}

func (r *Ref) UnmarshalText(text []byte) error {
	parsed, err := ParseRef(string(text))
	if err != nil {
		return fmt.Errorf("tool: decode reference: %w", err)
	}
	*r = parsed
	return nil
}

type MatchField string

const (
	MatchCommand   MatchField = "command"
	MatchPath      MatchField = "path"
	MatchTools     MatchField = "tools"
	MatchArguments MatchField = "arguments"
)

func (r Ref) MatchField() MatchField {
	name, _ := r.BuiltIn()
	switch name {
	case builtincontract.Shell:
		return MatchCommand
	case builtincontract.Read, builtincontract.Edit:
		return MatchPath
	case builtincontract.RunScript:
		return MatchTools
	default:
		return MatchArguments
	}
}
