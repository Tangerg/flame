package plugin

import (
	"regexp"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
)

const MaxRendererSelectorNameBytes = 256

var rendererNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_+-]*$`)

type RendererSelector struct {
	Kind   extension.RendererSelectorKind
	Server mcpserver.ServerName
	Name   string
	Shape  extension.ResultShape
}

func (s RendererSelector) exact() bool {
	if s.Kind != extension.RendererMCPTool && s.Server != (mcpserver.ServerName{}) {
		return false
	}
	switch s.Kind {
	case extension.RendererFileExtension, extension.RendererMarkdownFence:
		return s.Shape == "" && len(s.Name) <= MaxRendererSelectorNameBytes && rendererNamePattern.MatchString(s.Name)
	case extension.RendererBuiltInTool:
		return s.Shape == "" && builtin.Name(s.Name).Valid()
	case extension.RendererMCPTool:
		_, err := mcpserver.ParseRemoteToolName(s.Name)
		return s.Shape == "" && s.Server.Validate() == nil && err == nil
	case extension.RendererResultShape:
		return s.Name == "" && s.Shape.Valid()
	default:
		return false
	}
}
