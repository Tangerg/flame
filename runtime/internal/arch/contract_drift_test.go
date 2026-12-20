package arch

import (
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func readArtifact(t *testing.T, dir, name string) []byte {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Join(dir, name), err)
	}
	return content
}

func TestProtocolVersionAgreesEverywhere(t *testing.T) {
	contract := filepath.Join(moduleRoot(t), "contract")

	var openRPC struct {
		Info struct {
			Version string `json:"version"`
		} `json:"info"`
	}
	if err := json.Unmarshal(readArtifact(t, contract, "openrpc.json"), &openRPC); err != nil {
		t.Fatalf("decode OpenRPC: %v", err)
	}
	if openRPC.Info.Version != protocol.Version {
		t.Errorf("OpenRPC protocol %q != code %q", openRPC.Info.Version, protocol.Version)
	}

	var discovery protocol.DiscoverResponse
	if err := json.Unmarshal(readArtifact(t, contract, "samples/method.runtime.describe.resp.json"), &discovery); err != nil {
		t.Fatalf("decode discovery sample: %v", err)
	}
	if discovery.Revision != protocol.Version {
		t.Errorf("discovery revision %q != code %q", discovery.Revision, protocol.Version)
	}
}
