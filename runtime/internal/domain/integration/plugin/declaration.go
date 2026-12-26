package plugin

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
)

// Declaration is what the author of a package wrote about it, with the contract
// documents in place of the files that hold them.
type Declaration struct {
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	Label         Label             `json:"label"`
	Isolated      bool              `json:"isolated"`
	Backend       *Backend          `json:"backend,omitzero"`
	Contributions []Contribution    `json:"contributions"`
	Points        []Point           `json:"points"`
	PointValues   []PointValue      `json:"pointValues"`
	Components    []ClientComponent `json:"components"`
	TerminalViews []TerminalView    `json:"terminalViews"`
	Inputs        []Input           `json:"inputs"`
	Themes        []Theme           `json:"themes"`
	Locales       []Locale          `json:"locales"`
	Skills        []Skill           `json:"skills"`
}

// Refusal tells a person why a package or its configuration is not accepted.
type Refusal struct{ reason error }

func Refuse(reason error) error { return &Refusal{reason: reason} }

func (r *Refusal) Reason() string  { return r.reason.Error() }
func (r *Refusal) Error() string   { return "plugin: " + r.Reason() }
func (r *Refusal) Unwrap() []error { return []error{ErrInvalid, r.reason} }

// Admit accepts a declaration as a whole or refuses it. It completes what the
// contracts decide, so the result is the declaration to keep.
func (d Declaration) Admit() (Declaration, error) {
	d = d.clone()
	if err := d.admit(); err != nil {
		return Declaration{}, Refuse(err)
	}
	return d, nil
}

func (d *Declaration) admit() error {
	if !packagefile.ValidName(d.Name) {
		return fmt.Errorf("invalid package name %q", d.Name)
	}
	if d.Version == "" {
		return errors.New("the package has no version")
	}
	if err := d.Label.validate(); err != nil {
		return err
	}
	if d.Backend != nil {
		if err := d.Backend.validate(); err != nil {
			return fmt.Errorf("backend: %w", err)
		}
	}
	if len(d.Skills) > skills.MaxSkillsPerSource {
		return fmt.Errorf("a package has at most %d Skills", skills.MaxSkillsPerSource)
	}
	// The views and components refer to contributions whose contracts were
	// admitted before.
	for _, admit := range []func() error{
		func() error {
			return admitEach("contribution", d.Contributions, Contribution.name, d.admitContribution)
		},
		func() error { return admitEach("point", d.Points, Point.name, d.admitPoint) },
		func() error { return admitEach("point value", d.PointValues, PointValue.name, d.admitPointValue) },
		func() error { return admitEach("component", d.Components, ClientComponent.name, d.admitComponent) },
		func() error {
			return admitEach("terminal view", d.TerminalViews, TerminalView.name, d.admitTerminalView)
		},
		func() error { return admitEach("input", d.Inputs, Input.name, d.admitInput) },
		func() error { return admitEach("theme", d.Themes, Theme.name, (*Theme).admit) },
		func() error { return admitEach("locale", d.Locales, Locale.name, (*Locale).admit) },
		func() error { return admitEach("Skill", d.Skills, Skill.name, (*Skill).admit) },
	} {
		if err := admit(); err != nil {
			return err
		}
	}
	if d.Isolated {
		return d.validateIsolation()
	}
	return nil
}

// admitEach names the entry that a reason is about.
func admitEach[T any](kind string, entries []T, name func(T) string, admit func(*T) error) error {
	seen := make(map[string]bool, len(entries))
	for index := range entries {
		id := name(entries[index])
		if seen[id] {
			return fmt.Errorf("%s %q is declared twice", kind, id)
		}
		seen[id] = true
		if err := admit(&entries[index]); err != nil {
			return fmt.Errorf("%s %q: %w", kind, id, err)
		}
	}
	return nil
}

func validateDeclarationID(id string) error {
	if !identity.ValidDeclarationID(id) {
		return errors.New("an identity matches " + identity.DeclarationIDPattern)
	}
	return nil
}

func validateEntry(path, extension string) error {
	if !ValidResourcePath(path) || !strings.HasPrefix(path, Namespace+"/") || !strings.HasSuffix(path, extension) {
		return fmt.Errorf("the entry %q is no %s file beneath %s", path, extension, Namespace)
	}
	return nil
}

// known reports whether a value belongs to its closed vocabulary.
func known[T interface {
	~string
	JSONSchemaEnum() []string
}](value T) bool {
	return slices.Contains(value.JSONSchemaEnum(), string(value))
}

func (d *Declaration) contribution(id ContributionID) (Contribution, bool) {
	index := slices.IndexFunc(d.Contributions, func(value Contribution) bool { return value.ID == id })
	if index < 0 {
		return Contribution{}, false
	}
	return d.Contributions[index], true
}

func (d Declaration) clone() Declaration {
	d.Label = d.Label.clone()
	if d.Backend != nil {
		d.Backend = new(d.Backend.clone())
	}
	d.Contributions = cloneEach(d.Contributions, Contribution.clone)
	d.Points = slices.Clone(d.Points)
	d.PointValues = slices.Clone(d.PointValues)
	d.Components = cloneEach(d.Components, ClientComponent.clone)
	d.TerminalViews = cloneEach(d.TerminalViews, TerminalView.clone)
	d.Inputs = cloneEach(d.Inputs, Input.clone)
	d.Themes = slices.Clone(d.Themes)
	d.Locales = slices.Clone(d.Locales)
	d.Skills = slices.Clone(d.Skills)
	return d
}

func cloneEach[T any](values []T, clone func(T) T) []T {
	values = slices.Clone(values)
	for index := range values {
		values[index] = clone(values[index])
	}
	return values
}
