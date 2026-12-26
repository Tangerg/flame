package plugin

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// ContributionSource is a contribution as one release of its plugin declares it.
type ContributionSource struct {
	Installation   identity.InstallationID `json:"installation"`
	Release        framevalue.Digest       `json:"release"`
	Contribution   ContributionID          `json:"contribution"`
	Contract       string                  `json:"contract"`
	ContractDigest framevalue.Digest       `json:"contractDigest"`
}

func (s ContributionSource) Match(release Release) (Contribution, error) {
	declared, found := release.Contribution(s.Contribution)
	if !found || SourceOf(s.Installation, release, declared) != s {
		return Contribution{}, ErrStale
	}
	return declared, nil
}

func (s ContributionSource) Validate() error {
	if s.Contract == "" {
		return ErrInvalid
	}
	return errors.Join(s.Installation.Validate(), s.Release.Validate(), s.Contribution.Validate(), s.ContractDigest.Validate())
}

// Member names the contribution apart from its contract.
func (s ContributionSource) Member() extension.ContributionSource {
	return extension.ContributionSource{InstallationID: s.Installation.String(), Release: s.Release.String(), Contribution: s.Contribution.String()}
}

func (s ContributionSource) Dependency() Dependency {
	return Dependency{InstallationID: s.Installation, Digest: s.Release}
}

func (s ContributionSource) Choice() BindingChoice {
	return BindingChoice{Installation: s.Installation, Contribution: s.Contribution, ContractDigest: s.ContractDigest}
}

func SourceOf(id identity.InstallationID, release Release, declaration Contribution) ContributionSource {
	return ContributionSource{
		Installation: id, Release: release.Digest(), Contribution: declaration.ID,
		Contract: declaration.Contract.Config().Reference, ContractDigest: declaration.Contract.Identity().Digest(),
	}
}

func PointSourceOf(id identity.InstallationID, release Release, value PointValue) ContributionSource {
	return ContributionSource{
		Installation: id, Release: release.Digest(), Contribution: value.ID,
		Contract: value.Contract.Definition().Reference, ContractDigest: value.Contract.Identity().Digest(),
	}
}

func (s ContributionSource) Active(snapshot Snapshot) (Contribution, error) {
	if s.Installation != snapshot.Installation.ID() {
		return Contribution{}, ErrStale
	}
	declared, err := s.Match(snapshot.Selected)
	if err != nil {
		return Contribution{}, err
	}
	if !snapshot.Installation.Enabled() {
		return Contribution{}, Disabled.Require(snapshot.Selected.Label().Title)
	}
	return declared, nil
}
