package bootstrap

import (
	"os"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
)

func testRuntimeConfig(t *testing.T) assemblyConfig {
	t.Helper()
	return testRuntimeConfigAt(t, disttest.TempDirectory(t), disttest.TempDirectory(t))
}

func testRuntimeConfigAt(t *testing.T, dataDirectory, runnerDirectory string) assemblyConfig {
	t.Helper()

	workspace := t.TempDir()
	stores := openTestStores(t, dataDirectory)
	deployment := testsupport.CurrentDistribution(t)
	return assemblyConfig{
		distribution:     testDistributionPreset(t),
		deployment:       deployment,
		processRunner:    testsupport.NewProcessRunner(t, deployment, runnerDirectory),
		stores:           stores,
		defaultSelection: testsupport.MustModelSelection("anthropic", "claude-test"),
		approvalMode:     approval.ModeSafe,
		environment:      os.Environ(),
		userHome:         t.TempDir(), defaultWorkspacePath: workspace,
		skillsUserDir:  t.TempDir(),
		modelProviders: scriptedProviders{model: newReplyStub("ok")},
		buildID:        "sha256:0000000000000000000000000000000000000000000000000000000000000000",
	}
}

func openTestStores(t *testing.T, directory string) *persistence.Bundle {
	t.Helper()
	stores, err := persistence.Open(t.Context(), persistence.Config{
		DataDirectory: directory, ValidateDirectory: persistencefixture.UnleasedDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	return stores
}

func reopenTestStores(t *testing.T, cfg *assemblyConfig) {
	t.Helper()
	if err := cfg.stores.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.stores = openTestStores(t, cfg.stores.DataDirectory)
}
