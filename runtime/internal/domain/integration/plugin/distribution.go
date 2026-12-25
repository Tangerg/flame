package plugin

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
)

var ErrDistributionReview = errors.New("plugin: distribution update requires review")

// Distribution updates are authorized for one catalog entry. A package with
// the same name in a user archive or a remote catalog has no such authority.
func (i Installation) DistributionEntry() string {
	source := i.record.Source
	if source.CatalogID != releasecatalog.Distribution || source.SHA256 != i.record.Selected {
		return ""
	}
	return source.EntryID
}

func (s Snapshot) CheckManagement(mode Management) error {
	switch mode {
	case Manual:
		return nil
	case Distribution:
		if s.Installation.DistributionEntry() != s.Selected.Name() || s.FollowCatalog != "" {
			return ErrUntrusted
		}
		return nil
	default:
		return ErrInvalid
	}
}

// SelectStaged accepts the candidate. A release of the source that the
// installation follows is what the policy asked for. Any other release is a pin.
func (s Snapshot) SelectStaged() (Snapshot, error) {
	if s.Staged == nil {
		return Snapshot{}, ErrUnavailable
	}
	installation, err := s.Installation.Select(s.Selected, *s.Staged)
	if err != nil {
		return Snapshot{}, err
	}
	next := Snapshot{Installation: installation, Selected: *s.Staged, Management: Manual}
	switch {
	case s.Management == Distribution && installation.DistributionEntry() == next.Selected.Name():
		next.Management = Distribution
	case installation.record.Source.CatalogID == s.FollowCatalog && releasecatalog.Stable(next.Selected.Version()):
		next.FollowCatalog = s.FollowCatalog
	}
	return next, nil
}

// A distribution must not take over a staged slot or discard user settings.
// A manual selection can explicitly authorize a different configuration.
func (s Snapshot) Upgrade(target PackageSource, candidate Release) (Installation, error) {
	if s.Management != Distribution || s.Staged != nil {
		return Installation{}, ErrStale
	}
	if err := s.CheckManagement(s.Management); err != nil {
		return Installation{}, err
	}
	if target.CatalogID != releasecatalog.Distribution || target.EntryID != s.Installation.DistributionEntry() || target.SHA256 != candidate.Digest() {
		return Installation{}, ErrUntrusted
	}
	if err := s.Installation.checkReplacement(s.Selected, candidate, target); err != nil {
		return Installation{}, err
	}
	if candidate.Version() != s.Selected.Version() && !releasecatalog.Upgrade(s.Selected.Version(), candidate.Version()) {
		return Installation{}, fmt.Errorf("%w: version change", ErrDistributionReview)
	}
	if !candidate.withinAuthority(s.Selected) {
		return Installation{}, fmt.Errorf("%w: declared capabilities changed", ErrDistributionReview)
	}
	next, err := s.Installation.replace(s.Selected, candidate, target)
	if err != nil {
		return Installation{}, err
	}
	if !next.SameConfiguration(s.Installation) {
		return Installation{}, fmt.Errorf("%w: configuration would be discarded", ErrDistributionReview)
	}
	return next, nil
}

func (r Release) withinAuthority(previous Release) bool {
	if len(r.declaration.Diagnostics) != 0 || len(r.declaration.Servers) != len(previous.declaration.Servers) || len(r.declaration.Contributions) != len(previous.declaration.Contributions) {
		return false
	}
	for _, server := range r.declaration.Servers {
		old, found := previous.Server(server.Name)
		if !found || old.Runtime != server.Runtime || old.OnDemand && !server.OnDemand || old.ReceiptDatabase != server.ReceiptDatabase {
			return false
		}
	}
	for _, input := range r.declaration.Inputs {
		if input.Secret && !slices.ContainsFunc(previous.declaration.Inputs, func(old Input) bool {
			return old.Required == input.Required && old.takesSameValue(input)
		}) {
			return false
		}
	}
	for _, skill := range r.declaration.Skills {
		if !previous.declaresSkill(skill.Name) {
			return false
		}
	}
	for _, view := range r.declaration.TerminalViews {
		if !slices.ContainsFunc(previous.declaration.TerminalViews, func(old TerminalView) bool {
			return old.ID == view.ID && old.Contribution == view.Contribution && old.HostAction == view.HostAction
		}) {
			return false
		}
	}
	for _, point := range r.declaration.Points {
		if !slices.Contains(previous.declaration.Points, point) {
			return false
		}
	}
	for _, value := range r.declaration.PointValues {
		if !slices.ContainsFunc(previous.declaration.PointValues, func(old PointValue) bool {
			return old.ID == value.ID && old.Contract == value.Contract
		}) {
			return false
		}
	}
	for _, current := range r.declaration.Components {
		if !slices.ContainsFunc(previous.declaration.Components, current.withinContext) {
			return false
		}
	}
	for _, current := range r.declaration.Contributions {
		old, found := previous.Contribution(current.ID)
		if !found || current.Server != old.Server || current.Contract != old.Contract || !slices.Equal(current.ModelProviders, old.ModelProviders) || current.Background && !old.Background || current.AfterRun && !old.AfterRun {
			return false
		}
		for _, requirement := range current.Requires {
			if !slices.Contains(old.Requires, requirement) {
				return false
			}
		}
	}
	return true
}

// Selectors determine which host content reaches a component, even if the
// component keeps its name, placement and resource permissions.
func (c ClientComponent) withinContext(old ClientComponent) bool {
	if c.ID != old.ID || c.Scope != old.Scope || c.Placement != old.Placement || c.Contribution != old.Contribution ||
		c.Material != old.Material || c.TargetView != old.TargetView || c.SettingsIntent != old.SettingsIntent {
		return false
	}
	if (c.Selector == nil) != (old.Selector == nil) || c.Selector != nil && *c.Selector != *old.Selector {
		return false
	}
	for _, resource := range c.Resources {
		if !slices.Contains(old.Resources, resource) {
			return false
		}
	}
	return true
}
