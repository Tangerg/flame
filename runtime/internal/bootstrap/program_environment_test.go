package bootstrap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

// Each program finds the user's files, programs and network. Only the command
// that the user's agent runs sees the user's other variables, and nothing sees
// a key that Flame was started with.
func TestStartedProgramsFindTheAccountAndNoKeyOfFlame(t *testing.T) {
	t.Setenv("FLAME_APIKEY", "provider-key")
	t.Setenv("PROJECT_REGION", "of the user")
	t.Setenv("NO_PROXY", "intranet.example")
	seen := t.TempDir()
	server := filepath.Join(t.TempDir(), "server")
	if err := os.WriteFile(server, []byte("#!/bin/sh\nenv > '"+seen+"/server'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.approvalMode, cfg.mcpExecutables = approval.ModeYolo, []string{server}
	writeHookSource(t, cfg.userHome, `{"hooks":[{"event":"PreToolUse","matcher":"shell","command":"env > '`+seen+`/hook'"}]}`)
	f := connectCallingModel(t, cfg, shellCall("env > '"+seen+"/shell'", false))
	f.openSession()
	activateHookProvider(t, f.api)
	installExternalConnector(f.poMCPRuntime)

	if outcome := f.start().outcome(); outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run = %s", generatedJSON(t, outcome))
	}
	programs, err := f.api.query[*protocol.Page[protocol.Executable]](t.Context(), "host.executables", protocol.PageQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.api.command[*protocol.MCPStatus](t.Context(), "mcp.test", protocol.TestMCPServerRequest{Draft: &protocol.MCPServerDraft{
		Name: "started", Enabled: true, HandshakeMS: 5000,
		Connection: protocol.MCPConnectionWrite{
			Transport: protocol.MCPTransportStdio, Executable: &protocol.WriteRef{ID: programs.Data[0].ID, Version: programs.Data[0].Version},
			Args: []string{}, Env: map[string]protocol.SecretEdit{"SERVER_REGION": {Op: protocol.SecretSet, Value: new("configured")}},
		},
	}}); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct{ program, own, value string }{
		{"shell", "PROJECT_REGION", "of the user"},
		{"hook", "PROJECT_REGION", ""},
		{"server", "SERVER_REGION", "configured"},
	} {
		content, err := os.ReadFile(filepath.Join(seen, test.program))
		if err != nil {
			t.Fatal(err)
		}
		variables := make(map[string]string)
		for line := range strings.Lines(string(content)) {
			name, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
			variables[name] = value
		}
		if variables["HOME"] != cfg.userHome || variables["PATH"] != os.Getenv("PATH") || variables["NO_PROXY"] != "intranet.example" {
			t.Errorf("the %s does not find the user's account: HOME=%q PATH=%q NO_PROXY=%q", test.program, variables["HOME"], variables["PATH"], variables["NO_PROXY"])
		}
		if variables[test.own] != test.value || variables["FLAME_APIKEY"] != "" || variables["PLUGIN_DATA"] != "" {
			t.Errorf("the %s sees %s=%q, FLAME_APIKEY=%q, PLUGIN_DATA=%q", test.program, test.own, variables[test.own], variables["FLAME_APIKEY"], variables["PLUGIN_DATA"])
		}
	}
}
