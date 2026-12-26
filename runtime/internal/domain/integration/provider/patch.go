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

func (p Patch) SetsKey() bool { return p.APIKey.kind == changeSet }

func (p Patch) SetsConnection() bool { return p.SetsKey() || p.BaseURL.kind == changeSet }

// RequiresProfile reports whether the plugin of the provider has a say in the
// change. Removing a connection and turning the provider off need none.
func (p Patch) RequiresProfile() bool {
	return p.SetsConnection() || p.Enabled != nil && *p.Enabled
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
