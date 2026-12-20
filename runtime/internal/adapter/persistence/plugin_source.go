package persistence

import (
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type storedContributionSource struct {
	Installation   string            `json:"installation"`
	Release        framevalue.Digest `json:"release"`
	Contribution   string            `json:"contribution"`
	Contract       string            `json:"contract"`
	ContractDigest framevalue.Digest `json:"contractDigest"`
}

func storeSource(source plugin.ContributionSource) storedContributionSource {
	return storedContributionSource{Installation: source.Installation.String(), Release: source.Release, Contribution: source.Contribution.String(), Contract: source.Contract, ContractDigest: source.ContractDigest}
}
func (s storedContributionSource) source() (plugin.ContributionSource, error) {
	id, err := identity.ParseInstallation(s.Installation)
	if err != nil {
		return plugin.ContributionSource{}, err
	}
	declaration, err := plugin.ParseContributionID(s.Contribution)
	if err != nil {
		return plugin.ContributionSource{}, err
	}
	return plugin.ContributionSource{Installation: id, Release: s.Release, Contribution: declaration, Contract: s.Contract, ContractDigest: s.ContractDigest}, nil
}
