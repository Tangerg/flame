package bootstrap

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// What people wrote down in AGENTS.md files instructs every Run. When one of the
// files cannot be used, the message does not go out without it.
func TestAgentDocumentsInstructTheRunOrStopTheMessage(t *testing.T) {
	cfg := testRuntimeConfig(t)
	home := testsupport.Must(filesystem.CanonicalDirectory(cfg.userHome))
	parent := testsupport.Must(filesystem.CanonicalDirectory(cfg.defaultWorkspacePath))
	repository := filepath.Join(parent, "accounting")
	directory := filepath.Join(repository, "services", "billing")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	personal := filepath.Join(home, ".flame", "AGENTS.md")
	shared := filepath.Join(repository, "AGENTS.md")
	nearest := filepath.Join(directory, "AGENTS.md")
	write(filepath.Join(repository, ".git", "HEAD"), "ref: refs/heads/main\n")
	write(personal, "Answer in English.\n")
	write(shared, "Run every check.\n")
	write(nearest, "Never round an amount.\n")
	write(filepath.Join(repository, "services", "AGENTS.md"), "\n")
	write(filepath.Join(parent, "AGENTS.md"), "Belongs to another project.\n")

	r := openContextRuntimeIn(t, cfg, directory)
	installed := poMCPActivate(r.poMCPRuntime, filepath.Join(firstPartyPackages, "agentdocs"))
	r.awaitBackend(installed.ID, protocol.BackendRunning)
	documents := "\n\n## Instructions from AGENTS.md\n\n" +
		"<!-- From: " + personal + " -->\nAnswer in English.\n\n" +
		"<!-- From: " + shared + " -->\nRun every check.\n\n" +
		"<!-- From: " + nearest + " -->\nNever round an amount."
	if instructions := r.ask("What are the rules?"); !strings.HasSuffix(instructions, documents) {
		t.Fatalf("the instructions of the Run are %q", instructions)
	}

	write(nearest, strings.Repeat("a", 33<<10))
	total := 33<<10 + len("Answer in English.\n"+"Run every check.\n"+"\n")
	r.requireRefusal("Are these too many rules?", protocol.ErrPluginRefused, fmt.Sprintf(
		"AGENTS.md: the documents for this folder have %d bytes and the model gets at most %d; the longest is %s with %d bytes", total, 32<<10, nearest, 33<<10))

	key := filepath.Join(home, "key")
	write(key, "secret\n")
	if err := os.Remove(nearest); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(key, nearest); err != nil {
		t.Fatal(err)
	}
	r.requireRefusal("What does the linked file say?", protocol.ErrPluginRefused, fmt.Sprintf(
		"AGENTS.md: %s is a link to a file outside of %s", nearest, repository))
}
