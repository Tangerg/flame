package plugin

import (
	"fmt"
	"regexp"
)

type ThemeScheme string

const (
	ThemeDark  ThemeScheme = "dark"
	ThemeLight ThemeScheme = "light"
)

func (ThemeScheme) JSONSchemaEnum() []string { return []string{string(ThemeDark), string(ThemeLight)} }

type Theme struct {
	ID     string      `json:"id"`
	Title  string      `json:"title"`
	Scheme ThemeScheme `json:"scheme"`
	Colors ThemeColors `json:"colors"`
}

// ThemeColors replace the colors of the scheme that they name.
type ThemeColors struct {
	Background string `json:"background,omitzero"`
	Foreground string `json:"foreground,omitzero"`
	Accent     string `json:"accent,omitzero"`
	Muted      string `json:"muted,omitzero"`
	Border     string `json:"border,omitzero"`
}

var themeColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func ThemeColorPattern() string { return themeColor.String() }

func (t Theme) name() string { return t.ID }

func (t *Theme) admit() error {
	if err := validateDeclarationID(t.ID); err != nil {
		return err
	}
	if err := validateTitle(t.Title); err != nil {
		return err
	}
	if !known(t.Scheme) {
		return fmt.Errorf("unknown scheme %q", t.Scheme)
	}
	for _, color := range []string{t.Colors.Background, t.Colors.Foreground, t.Colors.Accent, t.Colors.Muted, t.Colors.Border} {
		if color != "" && !themeColor.MatchString(color) {
			return fmt.Errorf("the color %q does not match %s", color, themeColor)
		}
	}
	return nil
}
