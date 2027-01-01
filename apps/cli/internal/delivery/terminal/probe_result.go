package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func tellProviderProbe(to control.Notices, provider string, outcome protocol.ProbeState) {
	switch outcome {
	case protocol.ProbeReachable:
		to.Tell(provider + " is reachable")
	case protocol.ProbeNotConfigured:
		to.Warn(provider + " is not set up yet")
	case protocol.ProbeUnsupported:
		to.Warn(provider + " has no connection test")
	case protocol.ProbeNotEntitled:
		to.Warn("This subscription does not include " + provider)
	case protocol.ProbeQuotaExhausted:
		to.Warn("The quota for " + provider + " is exhausted")
	case protocol.ProbeInvalidCredentials:
		to.Warn(provider + " rejected the API key")
	case protocol.ProbeTimedOut:
		to.Warn(provider + " did not answer in time, check its address and the network")
	default:
		to.Warn(provider + " cannot be reached, check its settings")
	}
}

func tellServerTest(to control.Notices, name string, status protocol.MCPStatus) {
	server := "the MCP server " + name
	if status.State != protocol.MCPServerReady || status.ToolCount == nil {
		to.Warn(didNotConnect(server, status.Problem))
		return
	}
	to.Tell(server + " is reachable and provides " + countedNoun(*status.ToolCount, "tool"))
}
