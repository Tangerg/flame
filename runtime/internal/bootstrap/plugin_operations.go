package bootstrap

import (
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
)

// Only the host can reserve operations, including mixed contracts whose
// professional methods remain independently callable.
func hostOperations() (*plugins.HostOperations, error) {
	return plugins.NewHostOperations(
		plugins.Reservation{Contract: runmaintenance.Reference},
		plugins.Reservation{Contract: mcpconnector.Reference},
		plugins.Reservation{Contract: skilllearning.Reference},
		plugins.Reservation{Contract: hookprovider.Reference},
		plugins.Reservation{Contract: extension.ModelProviderContract},
		plugins.Reservation{Contract: planworkflow.Reference},
		plugins.Reservation{Contract: goalworkflow.Reference},
		plugins.Reservation{Contract: codemode.Reference},
		plugins.Reservation{Contract: pluginsdk.CompactionReference},
		plugins.Reservation{Contract: pluginsdk.SessionMarkdownReference},
		plugins.Reservation{Contract: pluginsdk.SessionTitleReference},
		plugins.Reservation{Contract: pluginsdk.FeedbackReference},
		plugins.Reservation{Contract: extension.WebContract},
		plugins.Reservation{Contract: extension.MemoryContract, Method: memorycontract.ContextV1Method},
		plugins.Reservation{Contract: extension.SandboxContract, Method: extension.SandboxExecute},
	)
}
