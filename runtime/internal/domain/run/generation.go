package run

import (
	"slices"

	"github.com/Tangerg/scope/core/chat"
)

// Generation is the sampling policy captured at admission. Resuming a parked
// tree or reopening its history must never apply a later caller's defaults.
type Generation struct {
	Temperature     *float64 `json:"temperature,omitzero"`
	MaxOutputTokens *int64   `json:"maxOutputTokens,omitzero"`
	TopP            *float64 `json:"topP,omitzero"`
	Stop            []string `json:"stop,omitempty"`
}

func GenerationFrom(options *chat.Options) Generation {
	if options == nil {
		return Generation{}
	}
	return Generation{
		Temperature: options.Temperature, MaxOutputTokens: options.MaxOutputTokens,
		TopP: options.TopP, Stop: options.Stop,
	}.Clone()
}

func (g Generation) Options() *chat.Options {
	if g.Temperature == nil && g.MaxOutputTokens == nil && g.TopP == nil && len(g.Stop) == 0 {
		return nil
	}
	opts := chat.Options{Temperature: g.Temperature, MaxOutputTokens: g.MaxOutputTokens, TopP: g.TopP, Stop: g.Stop}
	return new(opts.Clone())
}

func (g Generation) Validate() error {
	if options := g.Options(); options != nil {
		return options.Validate()
	}
	return nil
}

func (g Generation) Clone() Generation {
	if g.Temperature != nil {
		g.Temperature = new(*g.Temperature)
	}
	if g.MaxOutputTokens != nil {
		g.MaxOutputTokens = new(*g.MaxOutputTokens)
	}
	if g.TopP != nil {
		g.TopP = new(*g.TopP)
	}
	g.Stop = slices.Clone(g.Stop)
	return g
}

func (g Generation) Equal(other Generation) bool {
	return sameOption(g.Temperature, other.Temperature) && sameOption(g.MaxOutputTokens, other.MaxOutputTokens) && sameOption(g.TopP, other.TopP) && slices.Equal(g.Stop, other.Stop)
}

func sameOption[T comparable](a, b *T) bool {
	return a == b || a != nil && b != nil && *a == *b
}
