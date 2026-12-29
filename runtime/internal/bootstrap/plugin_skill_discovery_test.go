package bootstrap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	skillspec "github.com/Tangerg/scope/skills"
)

func writeSkillDocument(t *testing.T, library, instructions string) {
	t.Helper()
	directory := filepath.Join(library, "verify")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	document := "---\nname: verify\ndescription: Verify the change.\n---\n" + instructions + "\n"
	if err := os.WriteFile(filepath.Join(directory, skillspec.SkillFile), []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWaitingRunKeepsTheSkillsItStartedWith(t *testing.T) {
	const personal, project = "Follow the personal instructions.", "Follow the project instructions."
	for _, test := range []struct {
		name   string
		change func(*testing.T, *callingRuntime)
		state  protocol.ItemState
		want   string
	}{
		{
			name: "another skill takes its name", state: protocol.ItemSettled, want: personal,
			change: func(t *testing.T, f *callingRuntime) {
				writeSkillDocument(t, skilldocument.RepositoryDirectory(f.workspace()), project)
			},
		},
		{
			name: "an unselected library is invalid", state: protocol.ItemSettled, want: personal,
			change: func(t *testing.T, f *callingRuntime) {
				path := skilldocument.RepositoryDirectory(f.workspace())
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("not a library"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "the skill is deleted", state: protocol.ItemFailed, want: "does not exist",
			change: func(t *testing.T, f *callingRuntime) {
				if err := os.RemoveAll(filepath.Join(f.cfg.skillsUserDir, "verify")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "the library is replaced", state: protocol.ItemFailed, want: "does not exist",
			change: func(t *testing.T, f *callingRuntime) {
				if err := os.Rename(f.cfg.skillsUserDir, filepath.Join(t.TempDir(), "original")); err != nil {
					t.Fatal(err)
				}
				writeSkillDocument(t, f.cfg.skillsUserDir, "From a different library.")
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := openCallingRuntime(t, approval.ModeYolo,
				chat.ToolCall{Name: string(builtin.AskUser), Arguments: `{"questions":[{"question":"Shall I go on?"}]}`},
				chat.ToolCall{Name: string(builtin.LoadSkill), Arguments: `{"name":"verify"}`})
			writeSkillDocument(t, f.cfg.skillsUserDir, personal)
			installed := poMCPActivate(f.poMCPRuntime, filepath.Join(firstPartyPackages, "skills"))
			f.awaitBackend(installed.ID, protocol.BackendRunning)
			run := f.start()
			awaitBoundary(t, run.events, "the question")
			question := f.pendingRequest(run.id, protocol.RequestQuestion)

			f.must(delivery.PluginsSetEnablement, f.enablement(installed.ID, false), fixtureCommandKey("disable-skills"))
			test.change(t, f)
			f.poMCPRuntime = reopenPluginRuntime(t, f.poMCPRuntime, &f.cfg)
			f.poMCPRuntime.respond(replyTo(question, "Go on."), fixtureCommandKey("go-on"))

			finished := f.must(delivery.RunsGet, getRunRequest(t, f.api, run.id), "").(*protocol.RunDetail).Run
			if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("the waiting Run did not go on: %s", generatedJSON(t, finished))
			}
			call := run.lastCall()
			if body := generatedJSON(t, call.Body).String(); call.State != test.state || !strings.Contains(body, test.want) {
				t.Fatalf("loaded skill = %s %s, want %s with %q", call.State, body, test.state, test.want)
			}
		})
	}
}

func TestRunReadsSkillsFromItsSelectedDirectory(t *testing.T) {
	for _, change := range []string{"workspace", "library", "document"} {
		t.Run(change, func(t *testing.T) {
			f := openCallingRuntime(t, approval.ModeYolo, chat.ToolCall{Name: string(builtin.LoadSkill), Arguments: `{"name":"verify"}`})
			root := f.workspace()
			library := skilldocument.RepositoryDirectory(root)
			writeSkillDocument(t, library, "Selected instructions.")
			installed := poMCPActivate(f.poMCPRuntime, filepath.Join(firstPartyPackages, "skills"))
			f.awaitBackend(installed.ID, protocol.BackendRunning)
			prior := filepath.Join(t.TempDir(), "selected")
			substitute := t.TempDir()
			switch change {
			case "document":
				writeSkillDocument(t, substitute, "Edited instructions.")
			case "workspace":
				writeSkillDocument(t, skilldocument.RepositoryDirectory(substitute), "Different project.")
			case "library":
				root = library
				writeSkillDocument(t, substitute, "Different library.")
			}
			f.beforeCall = func() error {
				if change == "document" {
					return os.Rename(filepath.Join(substitute, "verify", skillspec.SkillFile), filepath.Join(library, "verify", skillspec.SkillFile))
				}
				if err := os.Rename(root, prior); err != nil {
					return err
				}
				return os.Rename(substitute, root)
			}
			run := f.start()
			if ended := run.end(); ended.Kind != runoutcome.Completed {
				t.Fatal(ended)
			}
			call := run.lastCall()
			body := generatedJSON(t, call.Body).String()
			if change == "document" {
				if call.State != protocol.ItemSettled || !strings.Contains(body, "Edited instructions.") {
					t.Fatalf("edited skill = %s %s", call.State, body)
				}
			} else if call.State != protocol.ItemFailed || strings.Contains(body, "Different ") {
				t.Fatalf("skill from another directory = %s %s", call.State, body)
			}
		})
	}
}
