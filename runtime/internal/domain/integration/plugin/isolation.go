package plugin

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

// An isolated package can only offer operations. Everything else would reach
// the host or ask it for more authority.
func (d Declaration) validateIsolation() error {
	if d.Backend == nil || d.Backend.Runtime != Native || len(d.Contributions) == 0 {
		return errors.New("an isolated package has a native backend and at least one contribution")
	}
	if len(d.Inputs)+len(d.Components)+len(d.TerminalViews)+len(d.Points)+len(d.PointValues)+len(d.Themes)+len(d.Locales)+len(d.Skills) > 0 {
		return errors.New("an isolated package declares nothing but its backend and contributions")
	}
	for _, contribution := range d.Contributions {
		if err := contribution.validateIsolation(); err != nil {
			return fmt.Errorf("isolated contribution %q: %w", contribution.ID, err)
		}
	}
	return nil
}

func (c Contribution) validateIsolation() error {
	if c.Background || len(c.Requires)+len(c.ModelProviders) > 0 {
		return errors.New("it can have no background work, requirements or model providers")
	}
	config := c.Contract.Config()
	if config.Composition != plugincontract.Collection || config.Scope != extension.ScopeInstallation {
		return errors.New("its contract is no collection with the scope installation")
	}
	for _, method := range c.Contract.Methods() {
		if method.Target() != extension.ScopeInstallation || (method.Kind() != frame.Query && method.Kind() != frame.Command) {
			return fmt.Errorf("the method %q is no query or command of the installation", method.Name())
		}
	}
	return nil
}
