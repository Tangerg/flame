package tool

import "github.com/Tangerg/flame/sdk/go/identity"

type ExposureChoice struct {
	Revision string
	Enabled  bool
}

type ExposurePolicy map[Ref]ExposureChoice

func (p ExposurePolicy) Choice(ref Ref) ExposureChoice {
	if choice, found := p[ref]; found {
		return choice
	}
	return ExposureChoice{Enabled: true}
}

func (c ExposureChoice) Version(serverVersion string, ref Ref) string {
	return identity.DigestStrings(serverVersion, ref.String(), c.Revision).String()
}
