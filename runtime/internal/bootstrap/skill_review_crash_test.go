package bootstrap

import (
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/protocol"
	skillspec "github.com/Tangerg/scope/skills"
	modernsqlite "modernc.org/sqlite"
)

const (
	skillReviewCrashHome   = "FLAME_TEST_SKILL_REVIEW_HOME"
	skillReviewCrashRunner = "FLAME_TEST_SKILL_REVIEW_RUNNER"
	skillReviewCrashMethod = "FLAME_TEST_SKILL_REVIEW_METHOD"
	skillReviewConflict    = "FLAME_TEST_SKILL_REVIEW_CONFLICT"
	skillReviewConfirmCut  = "FLAME_TEST_SKILL_REVIEW_CONFIRM_CUT"
	skillReviewCrashKey    = "finish-original-review"
	skillReviewFixtureName = "review-fixture"
	skillReviewFixtureFile = "original-review.json"
	skillReviewAuthoredDoc = "---\nname: " + skillReviewFixtureName + "\ndescription: A user-authored Skill.\n---\nKeep the authored document.\n"
)

func TestSkillReviewCrashChild(t *testing.T) {
	home := os.Getenv(skillReviewCrashHome)
	if home == "" {
		return
	}
	if err := modernsqlite.RegisterScalarFunction("test_skill_review_crash", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	cfg := skillReviewCrashConfig(t, home, os.Getenv(skillReviewCrashRunner))
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	ref := stageSkillReview(t, r, cfg, "original-proposal", "Use the original review instructions.")
	if os.Getenv(skillReviewConflict) != "" {
		directory := filepath.Join(cfg.skillsUserDir, ref.Name)
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, skillspec.SkillFile), []byte(skillReviewAuthoredDoc), 0600); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := json.Marshal(ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, skillReviewFixtureFile), encoded, 0600); err != nil {
		t.Fatal(err)
	}
	cut := `BEFORE UPDATE OF payload ON idempotency_records
		WHEN OLD.key = '` + skillReviewCrashKey + `' AND NEW.kind = 'response'
		`
	if os.Getenv(skillReviewConfirmCut) != "" {
		confirm, err := skilllearning.ConfirmMethod()
		if err != nil {
			t.Fatal(err)
		}
		cut = `BEFORE UPDATE OF phase ON plugin_commands
			WHEN json_extract(OLD.binding_json, '$.method') = '` + confirm.Method().Name() + `' AND NEW.phase = '` + string(plugin.CommandDispatched) + `'
			`
	}
	questionCrashDatabase(t, home, `CREATE TRIGGER interrupt_skill_review_acknowledgement `+cut+`BEGIN SELECT test_skill_review_crash(); END`)
	decision := protocol.SkillDecision(os.Getenv(skillReviewCrashMethod))
	result := r.Endpoint().Invoke(t.Context(), delivery.SkillsReview, reviewSkill(ref, decision), protocol.CommandOptions{IdempotencyKey: skillReviewCrashKey})
	t.Fatalf("public review receipt was not reached: %v", result.Failure)
}

func TestSkillReviewAcknowledgementSurvivesAbruptExit(t *testing.T) {
	for _, test := range []struct {
		name               string
		method             protocol.SkillDecision
		conflict           bool
		beforeConfirmation bool
	}{
		{name: "approved", method: protocol.SkillApprove},
		{name: "prepared confirmation", method: protocol.SkillApprove, beforeConfirmation: true},
		{name: "refused publication", method: protocol.SkillApprove, conflict: true},
		{name: "rejected", method: protocol.SkillReject},
	} {
		t.Run(test.name, func(t *testing.T) {
			home, runnerDir := disttest.TempDirectory(t), disttest.TempDirectory(t)
			testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDir)
			env := []string{skillReviewCrashHome + "=" + home,
				skillReviewCrashRunner + "=" + runnerDir, skillReviewCrashMethod + "=" + string(test.method)}
			if test.conflict {
				env = append(env, skillReviewConflict+"=1")
			}
			if test.beforeConfirmation {
				env = append(env, skillReviewConfirmCut+"=1")
			}
			requireCrash(t, "TestSkillReviewCrashChild", env...)
			questionCrashDatabase(t, home, "DROP TRIGGER interrupt_skill_review_acknowledgement")
			encoded, err := os.ReadFile(filepath.Join(home, skillReviewFixtureFile))
			if err != nil {
				t.Fatal(err)
			}
			var original protocol.SkillProposal
			if err := json.Unmarshal(encoded, &original); err != nil {
				t.Fatal(err)
			}
			cfg := skillReviewCrashConfig(t, home, runnerDir)
			r := poMCPOpen(t, cfg)
			installations := r.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation]).Data
			if len(installations) != 1 {
				t.Fatalf("restored review provider = %+v", installations)
			}
			waitCallContributorState(t, r, installations[0].ID, protocol.MCPServerReady)
			query := protocol.ListSkillProposalsRequest{WorkspaceID: original.WorkspaceID, Status: protocol.ProposalOpen}
			items := r.must(delivery.SkillsProposalsList, query, "").(*protocol.Page[protocol.SkillProposal]).Data

			if len(items) != 0 {
				t.Fatalf("decided proposal still open: %+v", items)
			}
			decided := query
			decided.Status = protocol.ProposalApproved
			if test.method == protocol.SkillReject {
				decided.Status = protocol.ProposalRejected
			}
			history := r.must(delivery.SkillsProposalsList, decided, "").(*protocol.Page[protocol.SkillProposal]).Data
			if len(history) != 1 || history[0].ID != original.ID || history[0].Status != decided.Status || history[0].Digest != original.Digest {
				t.Fatalf("decision lost before confirmation: %+v", history)
			}
			path := filepath.Join(cfg.skillsUserDir, original.Name, skillspec.SkillFile)
			if test.conflict {
				result := r.Endpoint().Invoke(t.Context(), delivery.SkillsReview, reviewSkill(original, test.method), protocol.CommandOptions{IdempotencyKey: skillReviewCrashKey})
				published, ok := result.Value.(*protocol.Publication)
				if result.Failure != nil || !ok || published.Decision != protocol.PublicationApproved || published.State != protocol.PublicationFailed || published.Problem == nil || published.Problem.Code != protocol.ErrProposalChanged.Error() {
					t.Fatalf("publication refusal replay = %v", result.Failure)
				}
				if content, err := os.ReadFile(path); err != nil || string(content) != skillReviewAuthoredDoc {
					t.Fatalf("publication refusal replaced authored document: %q, %v", content, err)
				}
				return
			}
			if test.method == protocol.SkillApprove {
				if content, err := os.ReadFile(path); err != nil || !strings.Contains(string(content), "Use the original review instructions.") {
					t.Fatalf("original approved document = %q, %v", content, err)
				}
				const later = "---\nname: review-fixture\ndescription: A later user edit.\n---\nUse the later instructions.\n"
				if err := os.WriteFile(path, []byte(later), 0600); err != nil {
					t.Fatal(err)
				}
				const laterArchive = "later-archive-awaiting-receipt"
				questionCrashDatabase(t, home, `CREATE TRIGGER refuse_later_skill_archive
					BEFORE UPDATE OF payload ON idempotency_records WHEN OLD.key = '`+laterArchive+`'
					BEGIN SELECT RAISE(ABORT, 'later archive receipt withheld'); END`)
				archive := r.Endpoint().Invoke(t.Context(), delivery.SkillsSetState, skillMoveQuery(r, original.Name, protocol.SkillArchived), protocol.CommandOptions{IdempotencyKey: laterArchive})
				if archive.Receipt == nil || !errors.Is(archive.Failure, protocol.ErrDispatchUnconfirmed) {
					t.Fatalf("later archive should await its own receipt: %v", archive.Failure)
				}
				path = filepath.Join(cfg.skillsUserDir, "_archive", original.Name, skillspec.SkillFile)
				defer func() {
					if content, err := os.ReadFile(path); err != nil || string(content) != later {
						t.Errorf("public approval replay rewrote the later document: %q, %v", content, err)
					}
				}()
			} else {
				replacement := stageSkillReview(t, r, cfg, "new-proposal", "Keep the replacement review open.")
				defer func() {
					items := r.must(delivery.SkillsProposalsList, query, "").(*protocol.Page[protocol.SkillProposal]).Data
					if len(items) != 1 || items[0].ID != replacement.ID {
						t.Errorf("public rejection replay changed another proposal: %+v", items)
					}
				}()
			}
			r.must(delivery.SkillsReview, reviewSkill(original, test.method), skillReviewCrashKey)
			if test.beforeConfirmation {
				if items := r.must(delivery.SkillsProposalsList, query, "").(*protocol.Page[protocol.SkillProposal]).Data; len(items) != 0 {
					t.Fatalf("the resumed confirmation did not close the proposal: %+v", items)
				}
			}
		})
	}
}

func TestSkillReviewsRequireCallerIdentity(t *testing.T) {
	for _, decision := range []protocol.SkillDecision{protocol.SkillApprove, protocol.SkillReject} {
		t.Run(string(decision), func(t *testing.T) {
			cfg := testRuntimeConfig(t)
			cfg.skillsUserDir = filepath.Join(cfg.stores.DataDirectory, "skills")
			r := poMCPOpen(t, cfg)
			installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
			waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
			ref := stageSkillReview(t, r, cfg, "proposal-requires-caller", "Keep the review open until approved.")
			result := r.Endpoint().Invoke(t.Context(), delivery.SkillsReview, reviewSkill(ref, decision), protocol.CommandOptions{})
			if !errors.Is(result.Failure, protocol.ErrInvalidParams) {
				t.Errorf("%s without a key = %+v, %v; want invalid params", decision, result.Value, result.Failure)
			}
			query := protocol.ListSkillProposalsRequest{WorkspaceID: ref.WorkspaceID, Status: protocol.ProposalOpen}
			pending := r.must(delivery.SkillsProposalsList, query, "").(*protocol.Page[protocol.SkillProposal]).Data
			if len(pending) != 1 || pending[0].ID != ref.ID {
				t.Errorf("review without a caller key consumed the proposal: %+v", pending)
			}
			path := filepath.Join(cfg.skillsUserDir, ref.Name, skillspec.SkillFile)
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("review without a caller key changed the document: %v", err)
			}
		})
	}
}

func TestCommittedSkillReviewAllowsShutdownBeforeAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	home := cfg.stores.DataDirectory
	cfg.skillsUserDir = filepath.Join(home, "skills")
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	const instructions = "Preserve the committed review after a Runtime restart."
	ref := stageSkillReview(t, r, cfg, "shutdown-proposal", instructions)

	const key = "approve-before-shutdown"
	questionCrashDatabase(t, home, `CREATE TRIGGER refuse_review_acknowledgement
		BEFORE UPDATE OF payload ON idempotency_records
		WHEN OLD.key = '`+key+`' AND NEW.kind = 'response'
		BEGIN SELECT RAISE(ABORT, 'review acknowledgement refused'); END`)
	allowReceipt := sync.OnceFunc(func() {
		questionCrashDatabase(t, home, "DROP TRIGGER refuse_review_acknowledgement")
	})
	defer allowReceipt()
	result := r.Endpoint().Invoke(t.Context(), delivery.SkillsReview, reviewSkill(ref, protocol.SkillApprove), protocol.CommandOptions{IdempotencyKey: key})
	if result.Receipt == nil || !errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("approval with a refused acknowledgement = %+v", result)
	}
	path := filepath.Join(cfg.skillsUserDir, ref.Name, skillspec.SkillFile)
	published, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(published), instructions) {
		t.Fatalf("committed Skill was not published: %q, %v", published, err)
	}

	if err := r.Close(); err != nil {
		t.Fatalf("Runtime shutdown depends on a recoverable review acknowledgement: %v", err)
	}
	allowReceipt()
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	r.must(delivery.SkillsReview, reviewSkill(ref, protocol.SkillApprove), key)
	query := protocol.ListSkillProposalsRequest{WorkspaceID: ref.WorkspaceID, Status: protocol.ProposalOpen}
	if remaining := r.must(delivery.SkillsProposalsList, query, "").(*protocol.Page[protocol.SkillProposal]); len(remaining.Data) != 0 {
		t.Fatalf("replay reopened the original review: %+v", remaining.Data)
	}
	if current, err := os.ReadFile(path); err != nil || string(current) != string(published) {
		t.Fatalf("replay changed the published Skill: %q, %v", current, err)
	}
}

func stageSkillReview(t *testing.T, r *poMCPRuntime, cfg assemblyConfig, key, instructions string) protocol.SkillProposal {
	t.Helper()
	ctx := operation.Start(t.Context(), extension.Model, "test-skill-review", key)
	ref, err := r.application.delivery.WorkspaceSkills.SubmitProposal(ctx, cfg.defaultWorkspacePath, skills.Proposal{
		Scope: skills.ScopeUser, Name: skillReviewFixtureName, Description: "Keep an exact Skill review outcome.",
		Instructions: instructions, Origin: skills.ProposalOriginRequested,
	})
	if err != nil {
		t.Fatal(err)
	}

	query := protocol.ListSkillProposalsRequest{WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath), Status: protocol.ProposalOpen}
	for _, proposal := range r.must(delivery.SkillsProposalsList, query, "").(*protocol.Page[protocol.SkillProposal]).Data {
		if proposal.ID == ref.Revision {
			return proposal
		}
	}
	t.Fatalf("missing staged proposal %s", ref.Revision)
	return protocol.SkillProposal{}
}

func skillReviewCrashConfig(t *testing.T, home, runnerDir string) assemblyConfig {
	t.Helper()
	cfg := testRuntimeConfigAt(t, home, runnerDir)
	cfg.userHome = cfg.stores.DataDirectory
	cfg.defaultWorkspacePath = cfg.stores.DataDirectory
	cfg.skillsUserDir = filepath.Join(cfg.stores.DataDirectory, "skills")
	return cfg
}
