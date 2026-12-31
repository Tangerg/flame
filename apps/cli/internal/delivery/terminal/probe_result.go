package terminal

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func tellProviderProbe(to notices, provider string, outcome protocol.ProbeState) {
	switch outcome {
	case protocol.ProbeReachable:
		to.tell(provider + " is reachable")
	case protocol.ProbeNotConfigured:
		to.warn(provider + " is not set up yet")
	case protocol.ProbeUnsupported:
		to.warn(provider + " has no connection test")
	case protocol.ProbeNotEntitled:
		to.warn("This subscription does not include " + provider)
	case protocol.ProbeQuotaExhausted:
		to.warn("The quota for " + provider + " is exhausted")
	case protocol.ProbeInvalidCredentials:
		to.warn(provider + " rejected the API key")
	case protocol.ProbeTimedOut:
		to.warn(provider + " did not answer in time, check its address and the network")
	default:
		to.warn(provider + " cannot be reached, check its settings")
	}
}

func tellServerTest(to notices, name string, status protocol.MCPStatus) {
	server := "the MCP server " + name
	if status.State != protocol.MCPServerReady || status.ToolCount == nil {
		to.warn(didNotConnect(server, status.Problem))
		return
	}
	to.tell(server + " is reachable and provides " + countedNoun(*status.ToolCount, "tool"))
}
