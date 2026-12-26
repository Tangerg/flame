package testsupport

import "testing"

func IsolateProviderEnvironment(t testing.TB) {
	t.Helper()
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	for _, name := range []string{"FLAME_APIKEY", "FLAME_BASEURL", "ANTHROPIC_API_KEY", "FLAME_MCP_SERVERS"} {
		t.Setenv(name, "")
	}
}
