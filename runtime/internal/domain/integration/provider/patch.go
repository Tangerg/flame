package provider

import "fmt"

type changeKind uint8

const (
	changePreserve changeKind = iota
	changeSet
	changeClear
)

type Change[T any] struct {
	kind  changeKind
	value T
}

func (c Change[T]) Format(state fmt.State, _ rune) {
	label := "preserve"
	switch c.kind {
	case changePreserve:
	case changeSet:
		label = "set"
	case changeClear:
		label = "clear"
	}
	_, _ = fmt.Fprintf(state, "Change{%s}", label)
}

func Set[T any](value T) Change[T] {
	return Change[T]{kind: changeSet, value: value}
}

func Clear[T any]() Change[T] { return Change[T]{kind: changeClear} }

func (c Change[T]) Empty() bool { return c.kind == changePreserve }

func (c Change[T]) apply(current T) T {
	if c.Empty() {
		return current
	}
	return c.value
}

type Patch struct {
	Enabled *bool
	APIKey  Change[APIKey]
	BaseURL Change[BaseURL]
}

func (p Patch) Empty() bool { return p.Enabled == nil && p.APIKey.Empty() && p.BaseURL.Empty() }

// Removing a saved destination or disabling it needs no live adapter.
func (p Patch) RequiresProfile() bool {
	return p.APIKey.kind == changeSet || p.BaseURL.kind == changeSet || p.Enabled != nil && *p.Enabled
}

func (p Patch) ClearsConnection() bool {
	return p.APIKey.kind == changeClear && p.BaseURL.kind == changeClear
}

// Apply saves a changed connection as a whole. One that says nothing else than
// the launched one is not saved, so removing what was saved always leads back to
// the launch configuration.
func (p Provider) Apply(patch Patch) (Provider, error) {
	current := p.Connection()
	next := current.At(patch.BaseURL.apply(current.baseURL))
	if next.key != current.key && patch.APIKey.Empty() && !p.usesLaunched() {
		return Provider{}, ErrCredentialDestination
	}
	next.key = patch.APIKey.apply(next.key)
	if next != current {
		if p.launched.covers(next) {
			next = Connection{}
		}
		p.saved = next
	}
	if patch.Enabled != nil {
		p.disabled = !*patch.Enabled
	}
	return p, nil
}
