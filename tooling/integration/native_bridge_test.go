package integration

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestActualNativeBridgeProjectionIsCurrent(t *testing.T) {
	repository, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	generated := filepath.Join(t.TempDir(), "desktop.generated.ts")
	command := exec.CommandContext(t.Context(), "go", "run", "-mod=readonly", "./cmd/bridgegen",
		"--source", ".", "--receiver", "DesktopHost", "--out", generated)
	command.Dir = filepath.Join(repository, "apps/desktop")
	command.Env = append(os.Environ(), "GOWORK=off")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("generate actual Desktop bridge: %v\n%s", err, output)
	}
	const published = "apps/web/src/platform/desktop.generated.ts"
	want, err := os.ReadFile(generated)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(repository, published))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is stale; run make generate", published)
	}
}
