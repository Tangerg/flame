package toolset

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

type identifiedTool interface{ ToolIdentity() tool.Identity }

// Identify says which Tool an executable is, whatever name it was given.
func Identify(executable toolcontract.Tool) (tool.Identity, error) {
	identified, found := toolcontract.As[identifiedTool](executable)
	if !found {
		return tool.Identity{}, errors.New("toolset: executable has no source identity")
	}
	identity := identified.ToolIdentity()
	return identity, identity.Validate()
}

type builtInTool struct {
	toolcontract.Tool
	ref tool.Ref
}

func (t builtInTool) Definition() toolcontract.Definition {
	definition := t.Tool.Definition()
	name, _ := t.ref.BuiltIn()
	definition.Title = name.Title()
	return definition
}

func (t builtInTool) ToolIdentity() tool.Identity { return tool.Identity{Ref: t.ref} }
func (t builtInTool) Unwrap() toolcontract.Tool   { return t.Tool }
