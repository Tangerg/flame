package plugin

import (
	"regexp"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
)

const MaxRendererSelectorNameBytes = 256

var rendererNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_+-]*$`)

type RendererSelector struct {
	Kind  extension.RendererSelectorKind
	Name  string
	Shape extension.ResultShape
}

func (s RendererSelector) exact() bool {
	switch s.Kind {
	case extension.RendererFileExtension, extension.RendererMarkdownFence:
		return s.Shape == "" && len(s.Name) <= MaxRendererSelectorNameBytes && rendererNamePattern.MatchString(s.Name)
	case extension.RendererBuiltInTool:
		return s.Shape == "" && builtin.Name(s.Name).Valid()
	case extension.RendererPluginTool:
		return s.Shape == "" && tool.ValidModelName(s.Name)
	case extension.RendererResultShape:
		return s.Name == "" && s.Shape.Valid()
	default:
		return false
	}
}
