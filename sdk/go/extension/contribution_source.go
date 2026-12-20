package extension

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type ContributionSource struct {
	InstallationID string `json:"installationId"`
	Release        string `json:"release"`
	Contribution   string `json:"contribution"`
}

func (s ContributionSource) Validate() error {
	if _, err := identity.ParseInstallation(s.InstallationID); err != nil {
		return err
	}
	if _, err := framevalue.ParseDigest(s.Release); err != nil {
		return err
	}
	if !identity.ValidDeclarationID(s.Contribution) {
		return errors.New("source: invalid contribution")
	}
	return nil
}

type AnnotationSource struct {
	ContributionSource
	ContractReference string `json:"contract"`
	ContractDigest    string `json:"contractDigest"`
}

func (s AnnotationSource) Validate() error {
	if s.ContractReference == "" {
		return errors.New("annotation: missing contract reference")
	}
	if _, err := framevalue.ParseDigest(s.ContractDigest); err != nil {
		return err
	}
	return s.ContributionSource.Validate()
}
