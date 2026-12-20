package plugin

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type ContributionSource struct {
	Installation   identity.InstallationID
	Release        framevalue.Digest
	Contribution   ContributionID
	Contract       string
	ContractDigest framevalue.Digest
}

func (s ContributionSource) Match(release Release) (Contribution, *plugincontract.Capability, error) {
	if release.Digest() != s.Release {
		return Contribution{}, nil, ErrStale
	}
	declared, found := release.Contribution(s.Contribution)
	if !found || declared.Contract.Digest() != s.ContractDigest {
		return Contribution{}, nil, ErrStale
	}
	contract, err := plugincontract.ParseCapability(declared.Contract.Bytes())
	if err != nil {
		return Contribution{}, nil, err
	}
	if contract.Config().Reference != s.Contract {
		return Contribution{}, nil, ErrStale
	}
	return declared, contract, nil
}

func (s ContributionSource) Validate() error {
	if s.Contract == "" {
		return ErrInvalid
	}
	return errors.Join(s.Installation.Validate(), s.Release.Validate(), s.Contribution.Validate(), s.ContractDigest.Validate())
}

func (s ContributionSource) Matches(snapshot Snapshot, declaration Contribution) bool {
	return s.Installation == snapshot.Installation.ID() && s.Release == snapshot.Selected.Digest() && s.Contribution == declaration.ID && s.ContractDigest == declaration.Contract.Digest()
}

func SourceOf(id identity.InstallationID, release Release, declaration Contribution, contract *plugincontract.Capability) ContributionSource {
	return ContributionSource{Installation: id, Release: release.Digest(), Contribution: declaration.ID, Contract: contract.Config().Reference, ContractDigest: declaration.Contract.Digest()}
}

func (s ContributionSource) Active(snapshot Snapshot) (Contribution, error) {
	if s.Installation != snapshot.Installation.ID() {
		return Contribution{}, ErrStale
	}
	declared, _, err := s.Match(snapshot.Selected)
	if err != nil {
		return Contribution{}, err
	}
	if !snapshot.Installation.ServerEnabled(declared.Server) {
		return Contribution{}, ErrDisabled
	}
	return declared, nil
}
