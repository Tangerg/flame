package plugin

import (
	"fmt"
	"regexp"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
)

const MaxRendererSelectorNameBytes = 256

var rendererNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_+-]*$`)

// RendererSelector names the content that a component shows: by its Shape for
// results of the kind resultShape, else by its Name.
type RendererSelector struct {
	Kind  extension.RendererSelectorKind `json:"kind"`
	Name  string                         `json:"name,omitzero"`
	Shape extension.ResultShape          `json:"shape,omitzero"`
}

func (s RendererSelector) validate() error {
	if s.Kind == extension.RendererResultShape {
		if s.Name != "" || !s.Shape.Valid() {
			return fmt.Errorf("a %s selector has a known shape and no name", s.Kind)
		}
		return nil
	}
	if s.Shape != "" || !s.named() {
		return fmt.Errorf("%q is no name for a %s selector", s.Name, s.Kind)
	}
	return nil
}

func (s RendererSelector) named() bool {
	switch s.Kind {
	case extension.RendererFileExtension, extension.RendererMarkdownFence:
		return len(s.Name) <= MaxRendererSelectorNameBytes && rendererNamePattern.MatchString(s.Name)
	case extension.RendererBuiltInTool:
		return builtin.Name(s.Name).Valid()
	case extension.RendererPluginTool:
		return tool.ValidModelName(s.Name)
	default:
		return false
	}
}
