package persistence

import (
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type storedBindingChoice struct {
	Installation   string            `json:"installation"`
	Contribution   string            `json:"contribution"`
	ContractDigest framevalue.Digest `json:"contractDigest"`
}

func storeChoice(source plugin.BindingChoice) storedBindingChoice {
	return storedBindingChoice{Installation: source.Installation.String(), Contribution: source.Contribution.String(), ContractDigest: source.ContractDigest}
}
func (s storedBindingChoice) choice() (plugin.BindingChoice, error) {
	id, err := identity.ParseInstallation(s.Installation)
	if err != nil {
		return plugin.BindingChoice{}, err
	}
	declaration, err := plugin.ParseContributionID(s.Contribution)
	if err != nil {
		return plugin.BindingChoice{}, err
	}
	return plugin.BindingChoice{Installation: id, Contribution: declaration, ContractDigest: s.ContractDigest}, nil
}
