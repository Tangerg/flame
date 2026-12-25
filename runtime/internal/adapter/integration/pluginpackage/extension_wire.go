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
	ID              mcpserver.ServerName  `json:"id"`
	Runtime         plugin.BackendRuntime `json:"runtime"`
	Entry           string                `json:"entry"`
	ReceiptDatabase string                `json:"receiptDatabase,omitzero"`
	Args            []string              `json:"args,omitzero"`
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

	Selector        *wireRendererSelector         `json:"selector,omitzero"`
	ID              plugin.ContributionID         `json:"id"`
	Title           string                        `json:"title"`
	LocalizedTitles map[string]string             `json:"localizedTitles,omitzero"`
	Scope           extension.ComponentScope      `json:"scope"`
	Placement       extension.ComponentPlacement  `json:"placement"`
	Entry           string                        `json:"entry"`
	Export          string                        `json:"export"`
	Contribution    *plugin.ContributionID        `json:"contribution,omitzero"`
	Material        *string                       `json:"material,omitzero"`
	SettingsIntent  *string                       `json:"settingsIntent,omitzero"`
	Resources       []extension.ComponentResource `json:"resources,omitzero"`
	InlineResult    bool                          `json:"inlineResult,omitzero"`
}

type wireInput struct {
	ID                    string               `json:"id"`
	Title                 string               `json:"title,omitzero"`
	LocalizedTitles       map[string]string    `json:"localizedTitles,omitzero"`
	Description           string               `json:"description,omitzero"`
	LocalizedDescriptions map[string]string    `json:"localizedDescriptions,omitzero"`
	Secret                bool                 `json:"secret,omitzero"`
	Required              bool                 `json:"required,omitzero"`
	Server                mcpserver.ServerName `json:"server"`
	Key                   string               `json:"key"`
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
	Server mcpserver.ServerName           `json:"server,omitzero"`
	Type   extension.RendererSelectorKind `json:"type"`
	Name   string                         `json:"name,omitempty"`
	Shape  extension.ResultShape          `json:"shape,omitempty"`
}
type wireThemeColors struct {
	Background *string `json:"background,omitempty"`
	Foreground *string `json:"foreground,omitempty"`
	Accent     *string `json:"accent,omitempty"`
	Muted      *string `json:"muted,omitempty"`
	Border     *string `json:"border,omitempty"`
}

func (v wireInput) domain() plugin.Input {
	return plugin.Input{
		ID: v.ID, Secret: v.Secret, Required: v.Required, Server: v.Server, Key: v.Key,
		Label: plugin.Label{Title: v.Title, Description: v.Description, LocalizedTitles: v.LocalizedTitles, LocalizedDescriptions: v.LocalizedDescriptions},
	}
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
