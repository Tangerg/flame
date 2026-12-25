package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/promptsource"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	skillspec "github.com/Tangerg/scope/skills"
)

// A waiting Run goes on with the skills it started with, whatever became of
// them and of the Skills plugin meanwhile.
func TestWaitingRunKeepsTheSkillsItStartedWith(t *testing.T) {
	const personal, project = "Follow the personal instructions.", "Follow the project instructions."
	for _, test := range []struct {
		name    string
		deleted bool
		state   protocol.ItemState
		want    string
	}{
		{name: "another skill takes its name", state: protocol.ItemSettled, want: personal},
		{name: "the skill is deleted", deleted: true, state: protocol.ItemFailed, want: "does not exist"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := openCallingRuntime(t, approval.ModeYolo,
				chat.ToolCall{Name: string(builtin.AskUser), Arguments: `{"questions":[{"question":"Shall I go on?"}]}`},
				chat.ToolCall{Name: string(builtin.LoadSkill), Arguments: `{"name":"verify"}`})
			write := func(library, instructions string) {
				t.Helper()
				directory := filepath.Join(library, "verify")
				document := "---\nname: verify\ndescription: Verify the change.\n---\n" + instructions + "\n"
				if err := errors.Join(os.MkdirAll(directory, 0o700), os.WriteFile(filepath.Join(directory, skillspec.SkillFile), []byte(document), 0o600)); err != nil {
					t.Fatal(err)
				}
			}
			write(f.cfg.skillsUserDir, personal)
			installed := poMCPActivate(f.poMCPRuntime, filepath.Join(firstPartyPackages, "skills"))
			waitCallContributorState(t, f.poMCPRuntime, installed.ID, protocol.MCPServerReady)
			run := f.start()
			awaitBoundary(t, run.events, "the question")
			question := f.pendingRequest(run.id, protocol.RequestQuestion)

			f.must(delivery.PluginsSetEnablement, f.enablement(installed.ID, false), fixtureCommandKey("disable-skills"))
			if test.deleted {
				if err := os.RemoveAll(filepath.Join(f.cfg.skillsUserDir, "verify")); err != nil {
					t.Fatal(err)
				}
			} else {
				write(promptsource.RepositorySkillDir(f.workspace()), project)
			}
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
