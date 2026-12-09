package toolset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/keylock"
)

func TestEditRefusesProtectedDirectories(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, ".git", "config")
	if err := os.MkdirAll(filepath.Dir(config), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("[core]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tools, err := openCWDTools(root, workspace.FileBrowser{}, nil, newReadTracker(), keylock.NewSet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tools.close(); err != nil {
			t.Error(err)
		}
	})

	refusal := callRejectedTool(t, t.Context(), tools.edit, editArguments(t, ".git/config", "[core]", "[hijacked]"))
	if !strings.Contains(refusal, "which file tools cannot change") {
		t.Fatalf("refusal = %q, want the protected-directory message", refusal)
	}
	if body, _ := os.ReadFile(config); string(body) != "[core]\n" {
		t.Fatalf(".git/config = %q, want it untouched", body)
	}
}
