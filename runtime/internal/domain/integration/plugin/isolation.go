package plugin

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/frame/sdk/go"
)

func (d Declaration) validateIsolation() error {
	if len(d.Servers) != 1 || len(d.Contributions) == 0 {
		return fmt.Errorf("%w: isolated release requires one native backend and at least one contribution", ErrInvalid)
	}
	server := d.Servers[0]
	if server.ReceiptDatabase != "" {
		return fmt.Errorf("%w: an isolated backend cannot export a local database", ErrInvalid)
	}
	if server.Runtime != Native {
		return fmt.Errorf("%w: isolated backend requires a packaged executable and a host-owned environment", ErrInvalid)
	}
	if len(d.Inputs)+len(d.Components)+len(d.TerminalViews)+len(d.Points)+len(d.PointValues)+len(d.Themes)+len(d.Locales)+len(d.Skills)+len(d.Diagnostics) > 0 {
		return fmt.Errorf("%w: isolated release may declare only its backend and explicit operations", ErrInvalid)
	}
	for _, contribution := range d.Contributions {
		if contribution.Background || contribution.AfterRun || len(contribution.Requires)+len(contribution.ModelProviders) > 0 {
			return fmt.Errorf("%w: isolated contribution %q requires extra authority", ErrInvalid, contribution.ID)
		}
		contract, err := plugincontract.ParseCapability(contribution.Contract.Bytes())
		if err != nil {
			return err
		}
		config := contract.Config()
		if config.Composition != plugincontract.Collection || config.Scope != extension.ScopeInstallation {
			return fmt.Errorf("%w: isolated contribution %q requires an installation-scoped collection", ErrInvalid, contribution.ID)
		}
		for _, method := range contract.Methods() {
			if method.Target() != extension.ScopeInstallation || (method.Kind() != frame.Query && method.Kind() != frame.Command) {
				return fmt.Errorf("%w: isolated contribution %q requires installation-scoped queries or commands", ErrInvalid, contribution.ID)
			}
		}
	}
	return nil
}
