package terminal

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func tellProviderProbe(to notices, providerID string, outcome protocol.ProbeState) {
	switch outcome {
	case protocol.ProbeNotConfigured:
		to.warn(providerID + " is not set up yet")
	case protocol.ProbeInvalidCredentials:
		to.warn(providerID + " rejected the API key")
	default:
		tellProbe(to, providerID, outcome)
	}
}

func tellServerProbe(to notices, name string, outcome protocol.ProbeState) {
	server := "the MCP server " + name
	if outcome == protocol.ProbeInvalidCredentials {
		to.warn(server + " wants a sign-in or other credentials")
		return
	}
	tellProbe(to, server, outcome)
}

func tellProbe(to notices, probed string, outcome protocol.ProbeState) {
	switch outcome {
	case protocol.ProbeReachable:
		to.tell(probed + " is reachable")
	case protocol.ProbeTimedOut:
		to.warn(probed + " did not answer in time, check its address and the network")
	case protocol.ProbeFailed:
		to.warn(probed + " cannot be reached, check its settings")
	case protocol.ProbeUnknown:
		to.warn("it is not known whether " + probed + " is reachable")
	default:
		to.warn(fmt.Sprintf("the test of %s has an unknown result: %s", probed, outcome))
	}
}
