package runtimebinding

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func TestWorkspaceCommandsKeepInstructionsSkillsAndTrustInTheSelectedDirectory(t *testing.T) {
	configureIntegrationRuntime(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	selected := filepath.Join(root, "review ")
	sibling := filepath.Join(root, "review")
	for _, dir := range []string{selected, sibling} {
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(filepath.Base(dir)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	skillDir := filepath.Join(selected, identity.AuthoredDirectory, "skills", "selected-review")
	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		t.Fatal(err)
	}
	const skill = "---\nname: selected-review\ndescription: Review this repository.\n---\nRead the selected instructions.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skill), 0o600); err != nil {
		t.Fatal(err)
	}
	conn := openIntegrationRuntime(t, root)
	location, err := conn.Resolve(t.Context(), selected)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := conn.ListAgentDocuments(t.Context(), location.ID)
	if err != nil || len(docs) != 1 || docs[0].Path != filepath.Join(selected, "AGENTS.md") {
		t.Errorf("selected instructions = %+v, %v", docs, err)
	}
	if _, err := conn.InspectSkill(t.Context(), location.ID, "selected-review"); err != nil {
		t.Errorf("selected skill: %v", err)
	}
	if err := conn.SetRepositoryTrust(t.Context(), workspace.RepositoryHookTrust{}, true); err == nil {
		t.Fatal("accepted repository trust without a target")
	}
	review, err := conn.RepositoryTrust(t.Context(), location.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.SetRepositoryTrust(t.Context(), review, true); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{selected, sibling} {
		target, err := conn.Resolve(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		trust, err := conn.RepositoryTrust(t.Context(), target.ID)
		if err != nil || trust.RepositoryRoot != dir || trust.Trusted != (dir == selected) {
			t.Errorf("trust for %q = %+v, %v", dir, trust, err)
		}
	}
}
