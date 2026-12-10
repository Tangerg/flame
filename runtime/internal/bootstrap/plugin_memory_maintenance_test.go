package bootstrap

import (
	"path/filepath"
	"testing"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
)

func TestMemoryMaintenanceRetainsInvalidInputRefusals(t *testing.T) {
	for _, test := range []struct{ name, session, project string }{
		{"session ID", "unparsed session", t.TempDir()},
		{"blank workspace", "ses_maintenance", " \t"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := poMCPOpen(t, testRuntimeConfig(t))
			installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
			request := installedCapabilityRequests(t, installed, "memory-provider", memorycontract.CapabilityJSON)
			input := memorycontract.MaintainV2Input{
				Compacted: true, SessionId: test.session, Project: test.project,
				Conversation: &memorycontract.Conversation{MessageCount: generatedNumber(t, "4"), Transcript: "captured conversation"},
			}
			requireReplayablePluginRefusal(t, r, request(memorycontract.MaintainV2Method, input), pluginsdk.InvalidInputCode)
		})
	}
}
