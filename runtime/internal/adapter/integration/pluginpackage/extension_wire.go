package pluginpackage

import (
	"encoding/json/jsontext"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
)

type wireContribution struct {
	ModelProviders string                `json:"modelProviders,omitzero"`
	Background     bool                  `json:"background,omitzero"`
	AfterRun       bool                  `json:"afterRun,omitzero"`
	ID             plugin.ContributionID `json:"id"`
	Server         mcpserver.ServerName  `json:"server"`
	Contract       string                `json:"contract"`
	Requires       []wireRequirement     `json:"requires,omitzero"`
}

// A backend starts from a packaged executable and its arguments, or from a
// Node entry.
type wireManagedBackend struct {
	ID      mcpserver.ServerName  `json:"id"`
	Command string                `json:"command,omitzero"`
	Args    []string              `json:"args,omitzero"`
	Runtime plugin.ManagedRuntime `json:"runtime,omitzero"`
	Entry   string                `json:"entry,omitzero"`
}

func (w wireManagedBackend) server() (plugin.Server, error) {
	switch {
	case w.Command == "" && w.Args == nil:
		return plugin.Server{Name: w.ID, Startup: plugin.ManagedBackend{Runtime: w.Runtime, Entry: w.Entry}}, nil
	case w.Command == "" || w.Runtime != "" || w.Entry != "":
		return plugin.Server{}, errors.New("a backend starts from either a command or a Node entry")
	}
	server := plugin.Server{Name: w.ID, Startup: plugin.DeclaredConnection{Connection: mcpserver.StdioConnection{Command: w.Command, Args: w.Args}}}
	if _, packaged := server.PackagedCommand(); !packaged {
		return plugin.Server{}, errors.New("a backend command must be a packaged executable")
	}
	return server, nil
}

type wireRequirement struct {
	ID       plugin.ContributionID `json:"id"`
	Contract string                `json:"contract"`
	Optional bool                  `json:"optional,omitzero"`
}

type wirePoint struct {
	ID       plugin.ContributionID `json:"id"`
	Contract string                `json:"contract"`
}

type wirePointValue struct {
	ID       plugin.ContributionID `json:"id"`
	Contract string                `json:"contract"`
	Value    jsontext.Value        `json:"value"`
}

type wireComponent struct {
	ToolCategory builtin.ToolCategory `json:"toolCategory,omitzero"`
	TargetView   string               `json:"targetView,omitzero"`

	Selector        *wireRendererSelector        `json:"selector,omitzero"`
	ID              plugin.ContributionID        `json:"id"`
	Title           string                       `json:"title"`
	LocalizedTitles map[string]string            `json:"localizedTitles,omitzero"`
	Scope           extension.ComponentScope     `json:"scope"`
	Placement       extension.ComponentPlacement `json:"placement"`
	Entry           string                       `json:"entry"`
	Export          string                       `json:"export"`
	Contribution    *plugin.ContributionID       `json:"contribution,omitzero"`
	Material        *string                      `json:"material,omitzero"`
	SettingsIntent  *string                      `json:"settingsIntent,omitzero"`
	InlineResult    bool                         `json:"inlineResult,omitzero"`
}

type wireInput struct {
	ID       string               `json:"id"`
	Secret   bool                 `json:"secret,omitzero"`
	Required bool                 `json:"required,omitzero"`
	Server   mcpserver.ServerName `json:"server"`
	Target   string               `json:"target"`
	Key      string               `json:"key,omitempty"`
}
type wireTheme struct {
	ID     string          `json:"id"`
	Title  string          `json:"title"`
	Scheme string          `json:"scheme"`
	Colors wireThemeColors `json:"colors"`
}
type wireLocale struct {
	Tag   string `json:"tag"`
	Title string `json:"title"`
	Entry string `json:"entry"`
}
type wireRendererSelector struct {
	Type  extension.RendererSelectorKind `json:"type"`
	Name  string                         `json:"name,omitempty"`
	Shape extension.ResultShape          `json:"shape,omitempty"`
}
type wireThemeColors struct {
	Background *string `json:"background,omitempty"`
	Foreground *string `json:"foreground,omitempty"`
	Accent     *string `json:"accent,omitempty"`
	Muted      *string `json:"muted,omitempty"`
	Border     *string `json:"border,omitempty"`
}

func (v wireInput) domain() plugin.Input {
	return plugin.Input{ID: v.ID, Secret: v.Secret, Required: v.Required, Server: v.Server, Target: plugin.InputTarget(v.Target), Key: v.Key}
}

func (v wireTheme) domain() (plugin.Theme, error) {
	var colors plugin.ThemeColors
	for _, member := range []struct {
		authored *string
		target   *string
	}{
		{v.Colors.Background, &colors.Background},
		{v.Colors.Foreground, &colors.Foreground},
		{v.Colors.Accent, &colors.Accent},
		{v.Colors.Muted, &colors.Muted},
		{v.Colors.Border, &colors.Border},
	} {
		if member.authored == nil {
			continue
		}
		if *member.authored == "" {
			return plugin.Theme{}, errors.New("pluginpackage: theme color is empty")
		}
		*member.target = *member.authored
	}
	return plugin.Theme{ID: v.ID, Title: v.Title, Scheme: plugin.ThemeScheme(v.Scheme), Colors: colors}, nil
}
