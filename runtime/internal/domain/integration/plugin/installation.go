package plugin

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const Namespace = "io.github.tangerg.flame"
const MaxInstallations = 128

var (
	ErrGrantRequired   = errors.New("plugin: required credential is not configured")
	ErrDependencyInUse = errors.New("plugin: required by an active installation")
	ErrLocaleMissing   = errors.New("plugin: locale missing")
	ErrAssetForbidden  = errors.New("plugin: resource does not belong to component")
	ErrInvalid         = errors.New("plugin: invalid installation")
	ErrVersionConflict = errors.New("plugin: installation version changed")
	ErrStale           = errors.New("plugin: stale release")
	ErrInUse           = errors.New("plugin: release is in use")
	ErrNotFound        = errors.New("plugin: installation not found")
)

type Record struct {
	ID             identity.InstallationID
	Source         PackageSource
	Selected       framevalue.Digest
	Staged         *StagedPackage
	Enabled        bool
	Values         map[string]string
	DisabledSkills []string
}

type ValueChange struct {
	value *string
}

func SetValue(value string) ValueChange { return ValueChange{value: &value} }
func ClearValue() ValueChange           { return ValueChange{} }

// A delta: unnamed members keep their value, so a client never echoes state it
// cannot read, such as a configured secret.
type Configuration struct {
	Values          map[string]ValueChange
	SkillEnablement map[string]bool
}

type StagedPackage struct {
	Digest framevalue.Digest
	Source PackageSource
}

type Management string

const (
	Manual       Management = "manual"
	Distribution Management = "distribution"
)

type Snapshot struct {
	Management    Management
	Version       string
	Installation  Installation
	Selected      Release
	Staged        *Release
	FollowCatalog string
}

type Installation struct{ record Record }

func New(id identity.InstallationID, source PackageSource, release Release) (Installation, error) {
	return Restore(Record{ID: id, Source: source, Selected: release.Digest(), Values: map[string]string{}}, release, nil)
}

const (
	MaximumValueCharacters       = 8192
	MaximumCommandTextCharacters = 256
	MaximumRoleCharacters        = 256
)

func Restore(r Record, selected Release, staged *Release) (Installation, error) {
	if err := r.ID.Validate(); err != nil {
		return Installation{}, fmt.Errorf("%w: installation identity: %w", ErrInvalid, err)
	}
	if err := r.Source.Validate(); err != nil {
		return Installation{}, err
	}
	if err := r.bindReleases(selected, staged); err != nil {
		return Installation{}, err
	}
	if err := validateValues(selected, r.Values); err != nil {
		return Installation{}, err
	}
	if err := r.validateDisabled(selected); err != nil {
		return Installation{}, err
	}
	if r.Enabled {
		if err := requiredValues(selected, r.Values); err != nil {
			return Installation{}, err
		}
	}
	record := clone(r)
	if record.Values == nil {
		record.Values = map[string]string{}
	}
	slices.Sort(record.DisabledSkills)
	return Installation{record: record}, nil
}

func (r Record) bindReleases(selected Release, staged *Release) error {
	if err := r.Selected.Validate(); err != nil {
		return fmt.Errorf("%w: selected release: %w", ErrInvalid, err)
	}
	if selected.Digest() != r.Selected {
		return fmt.Errorf("%w: selected release binding", ErrStale)
	}
	if r.Staged == nil {
		if staged != nil {
			return fmt.Errorf("%w: unexpected staged release", ErrStale)
		}
		return nil
	}
	if err := r.Staged.Source.Validate(); err != nil {
		return err
	}
	if err := r.Staged.Digest.Validate(); err != nil {
		return fmt.Errorf("%w: staged release: %w", ErrInvalid, err)
	}
	if staged == nil || staged.Digest() != r.Staged.Digest {
		return fmt.Errorf("%w: staged release binding", ErrStale)
	}
	return validateStaged(selected, *staged)
}

func (r Record) validateDisabled(selected Release) error {
	for index, name := range r.DisabledSkills {
		if !selected.declaresSkill(name) {
			return fmt.Errorf("%w: unknown disabled skill %q", ErrInvalid, name)
		}
		if slices.Contains(r.DisabledSkills[:index], name) {
			return fmt.Errorf("%w: duplicate disabled skill %q", ErrInvalid, name)
		}
	}
	return nil
}

func clone(r Record) Record {
	if r.Staged != nil {
		staged := *r.Staged
		r.Staged = &staged
	}
	r.Values = maps.Clone(r.Values)
	r.DisabledSkills = slices.Clone(r.DisabledSkills)
	return r
}

func (i Installation) Snapshot() Record            { return clone(i.record) }
func (i Installation) ID() identity.InstallationID { return i.record.ID }
func (i Installation) Selected() framevalue.Digest { return i.record.Selected }
func (i Installation) Enabled() bool               { return i.record.Enabled }

func (i Installation) SameConfiguration(other Installation) bool {
	return maps.Equal(i.record.Values, other.record.Values) &&
		slices.Equal(i.record.DisabledSkills, other.record.DisabledSkills)
}

func (i Installation) bound(release Release) error {
	if release.Digest() != i.record.Selected {
		return fmt.Errorf("%w: release %s is not selected %s", ErrStale, release.Digest(), i.record.Selected)
	}
	return nil
}

type StagedRelease struct {
	source  PackageSource
	release Release
}

func (s StagedRelease) Digest() framevalue.Digest { return s.release.Digest() }
func (s StagedRelease) Release() Release          { return s.release }
func (s StagedRelease) Source() PackageSource     { return s.source }

func (i Installation) Stage(selected, candidate Release, source PackageSource) (StagedRelease, error) {
	if err := i.checkReplacement(selected, candidate, source); err != nil {
		return StagedRelease{}, err
	}
	return StagedRelease{release: candidate, source: source}, nil
}

func (i Installation) checkReplacement(selected, candidate Release, source PackageSource) error {
	if err := source.Validate(); err != nil {
		return err
	}
	if err := i.bound(selected); err != nil {
		return err
	}
	return validateStaged(selected, candidate)
}

func validateStaged(selected, candidate Release) error {
	if candidate.declaration.Isolated != selected.declaration.Isolated {
		return fmt.Errorf("%w: this release changes the installation's isolation profile", ErrInvalid)
	}
	if candidate.Name() != selected.Name() {
		return fmt.Errorf("%w: this is a release of %s, not of %s", ErrInvalid, candidate.Name(), selected.Name())
	}
	if candidate.Digest() == selected.Digest() {
		return fmt.Errorf("%w: this release is already in use", ErrInvalid)
	}
	return nil
}

func (i Installation) Select(selected, staged Release) (Installation, error) {
	if err := i.bound(selected); err != nil {
		return Installation{}, err
	}
	if i.record.Staged == nil || staged.Digest() != i.record.Staged.Digest {
		return Installation{}, fmt.Errorf("%w: release was prepared for another selection", ErrStale)
	}
	return i.replace(selected, staged, i.record.Staged.Source)
}

func (i Installation) replace(selected, staged Release, source PackageSource) (Installation, error) {
	next := Record{ID: i.record.ID, Source: source, Selected: staged.Digest(), Enabled: i.record.Enabled, Values: map[string]string{}}
	for id, value := range i.record.Values {
		if retainsInput(selected, staged, id) {
			next.Values[id] = value
		}
	}
	for _, name := range i.record.DisabledSkills {
		if staged.declaresSkill(name) {
			next.DisabledSkills = append(next.DisabledSkills, name)
		}
	}
	if next.Enabled {
		if err := requiredValues(staged, next.Values); err != nil {
			return Installation{}, err
		}
	}
	return Installation{record: next}, nil
}

// A secret is bound to the exact release that received it.
func retainsInput(selected, staged Release, id string) bool {
	before, declared := selected.input(id)
	after, redeclared := staged.input(id)
	if !declared || !redeclared || !before.takesSameValue(after) {
		return false
	}
	return !after.Secret || selected.Digest() == staged.Digest()
}

func (i Installation) Enable(release Release) (Installation, error) {
	if err := i.bound(release); err != nil {
		return Installation{}, err
	}
	if err := requiredValues(release, i.record.Values); err != nil {
		return Installation{}, err
	}
	next := clone(i.record)
	next.Enabled = true
	return Installation{record: next}, nil
}

func (i Installation) Disable() Installation {
	next := clone(i.record)
	next.Enabled = false
	return Installation{record: next}
}

func (i Installation) Configure(release Release, configuration Configuration) (Installation, error) {
	if err := i.bound(release); err != nil {
		return Installation{}, err
	}
	values := maps.Clone(i.record.Values)
	for key, change := range configuration.Values {
		if _, declared := release.input(key); !declared {
			return Installation{}, fmt.Errorf("%w: unknown input %q", ErrInvalid, key)
		}
		if change.value == nil {
			delete(values, key)
		} else {
			values[key] = *change.value
		}
	}
	if err := validateValues(release, values); err != nil {
		return Installation{}, err
	}
	disabledSkills := slices.Clone(i.record.DisabledSkills)
	for name, enabled := range configuration.SkillEnablement {
		if !release.declaresSkill(name) {
			return Installation{}, fmt.Errorf("%w: unknown skill %q", ErrInvalid, name)
		}
		disabledSkills = slices.DeleteFunc(disabledSkills, func(existing string) bool { return existing == name })
		if !enabled {
			disabledSkills = append(disabledSkills, name)
		}
	}
	slices.Sort(disabledSkills)
	if i.record.Enabled {
		if err := requiredValues(release, values); err != nil {
			return Installation{}, err
		}
	}
	next := clone(i.record)
	next.Values = values
	next.DisabledSkills = disabledSkills
	return Installation{record: next}, nil
}

func validateValueText(key, value string) error {
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return fmt.Errorf("%w: input %q encoding", ErrInvalid, key)
	}
	if utf8.RuneCountInString(value) > MaximumValueCharacters {
		return fmt.Errorf("%w: input %q length", ErrInvalid, key)
	}
	return nil
}

func validateValues(release Release, values map[string]string) error {
	for key, value := range values {
		if _, declared := release.input(key); !declared {
			return fmt.Errorf("%w: unknown input %q", ErrInvalid, key)
		}
		if err := validateValueText(key, value); err != nil {
			return err
		}
	}
	return nil
}

func requiredValues(release Release, values map[string]string) error {
	for _, input := range release.declaration.Inputs {
		if input.Required && values[input.ID] == "" {
			if input.Secret {
				return fmt.Errorf("%w: %s", ErrGrantRequired, input.ID)
			}
			return fmt.Errorf("%w: required input %q", ErrInvalid, input.ID)
		}
	}
	return nil
}

type InputPresence string

const (
	InputUnset      InputPresence = "unset"
	InputConfigured InputPresence = "configured"
	InputValue      InputPresence = "value"
)

type InputState struct {
	presence InputPresence
	value    string
}

func (s InputState) Presence() InputPresence { return s.presence }

func (s InputState) Value() (string, bool) { return s.value, s.presence == InputValue }

type View struct {
	ID             identity.InstallationID
	Source         PackageSource
	Enabled        bool
	Inputs         map[string]InputState
	DisabledSkills []string
}

func (i Installation) View(release Release) (View, error) {
	if err := i.bound(release); err != nil {
		return View{}, err
	}
	inputs := make(map[string]InputState, len(release.declaration.Inputs))
	for _, input := range release.declaration.Inputs {
		value, configured := i.record.Values[input.ID]
		switch {
		case !configured:
			inputs[input.ID] = InputState{presence: InputUnset}
		case input.Secret:
			inputs[input.ID] = InputState{presence: InputConfigured}
		default:
			inputs[input.ID] = InputState{presence: InputValue, value: value}
		}
	}
	return View{
		ID:             i.record.ID,
		Source:         i.record.Source,
		Enabled:        i.record.Enabled,
		Inputs:         inputs,
		DisabledSkills: slices.Clone(i.record.DisabledSkills),
	}, nil
}

func (i Installation) Dependency() Dependency {
	return Dependency{InstallationID: i.record.ID, Digest: i.record.Selected}
}

func (i Installation) EnabledSkills(release Release) ([]Skill, error) {
	if err := i.bound(release); err != nil {
		return nil, err
	}
	if !i.Enabled() {
		return nil, nil
	}
	var enabled []Skill
	for _, skill := range release.declaration.Skills {
		if !slices.Contains(i.record.DisabledSkills, skill.Name) {
			enabled = append(enabled, skill)
		}
	}
	return enabled, nil
}

func (i Installation) authorizePresentation(release Release, digest framevalue.Digest) error {
	if i.Selected() != digest || release.Digest() != digest {
		return fmt.Errorf("%w: presentation release", ErrStale)
	}
	if !i.Enabled() {
		return Disabled.Require(release.Label().Title)
	}
	return nil
}

func (i Installation) ExecutionChanged(previous Installation) bool {
	return i.record.Selected != previous.record.Selected ||
		i.Enabled() != previous.Enabled() ||
		!i.SameConfiguration(previous)
}

// ChangesBackend reports whether the change from previous decides what process
// the plugin runs.
func (i Installation) ChangesBackend(previous Installation, before, after Release) (bool, error) {
	if err := errors.Join(previous.bound(before), i.bound(after)); err != nil {
		return false, err
	}
	if before.declaration.Backend == nil && after.declaration.Backend == nil {
		return false, nil
	}
	return before.Digest() != after.Digest() || i.Enabled() != previous.Enabled() || !maps.Equal(i.record.Values, previous.record.Values), nil
}
