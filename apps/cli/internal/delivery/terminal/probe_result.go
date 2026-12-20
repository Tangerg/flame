package terminal

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func providerProbeMessage(providerID string, outcome protocol.ProbeState) (string, error) {
	switch outcome {
	case protocol.ProbeReachable:
		return "provider " + providerID + " is reachable", nil
	case protocol.ProbeNotConfigured:
		return "provider " + providerID + " failed: provider configuration is incomplete; configure its credentials and required endpoint", nil
	case protocol.ProbeInvalidCredentials:
		return "provider " + providerID + " failed: credentials were rejected; update the provider API key and check its permissions", nil
	case protocol.ProbeTimedOut:
		return "provider " + providerID + " failed: the probe timed out; check the endpoint and connectivity before testing again", nil
	case protocol.ProbeUnknown:
		return "provider " + providerID + " probe outcome is unknown", nil
	case protocol.ProbeFailed:
		return "provider " + providerID + " failed: the probe failed; check the configuration and runtime diagnostics", nil
	default:
		return "", fmt.Errorf("runtime contract violation: provider test outcome %q", outcome)
	}
}

func mcpProbeMessage(candidate string, outcome protocol.ProbeState) (string, error) {
	switch outcome {
	case protocol.ProbeReachable:
		return "MCP candidate is reachable · " + candidate, nil
	case protocol.ProbeInvalidCredentials:
		return "MCP candidate failed · authorization is required; sign in to the MCP server or update its credentials", nil
	case protocol.ProbeTimedOut:
		return "MCP candidate failed · the probe timed out; check the endpoint and connectivity before testing again", nil
	case protocol.ProbeFailed:
		return "MCP candidate failed · the probe failed; check the configuration and runtime diagnostics", nil
	default:
		return "", fmt.Errorf("runtime contract violation: MCP test outcome %q", outcome)
	}
}
