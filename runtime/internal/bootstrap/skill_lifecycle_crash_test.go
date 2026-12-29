package bootstrap

import (
	"context"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	skillspec "github.com/Tangerg/scope/skills"
	modernsqlite "modernc.org/sqlite"
)

const (
	skillMoveCrashVariable = "FLAME_TEST_SKILL_MOVE_CRASH"
	skillMoveCutVariable   = "FLAME_TEST_SKILL_MOVE_CUT"
	skillMoveBeforeRename  = "before_rename"
	skillMoveBeforeReceipt = "before_receipt"
	skillMoveCrashName     = "original-skill"
	skillMoveCrashKey      = "test-command-original-skill-move"
	skillMoveCrashDocument = "---\nname: original-skill\ndescription: Keep all authored resources.\n---\nFollow the original instructions.\n"
	skillMoveCrashResource = "original skill resource"
)

func TestSkillMoveCrashHelper(t *testing.T) {
	method := protocol.SkillState(os.Getenv(skillMoveCrashVariable))
	if method == "" {
		return
	}
	home := os.Getenv("FLAME_HOME")
	point := os.Getenv(skillMoveCutVariable)
	if err := modernsqlite.RegisterScalarFunction("test_skill_lifecycle_crash", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			if point == skillMoveBeforeRename {
				return nil, os.WriteFile(filepath.Join(home, "skills", "_archive"), nil, 0o600)
			}
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	runtime := restartAfterSkillMove(t)
	request := skillMoveQuery(runtime, skillMoveCrashName, method)
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "original-move.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	cut := "BEFORE UPDATE OF payload ON idempotency_records"
	if point == skillMoveBeforeRename {
		cut = "AFTER INSERT ON pending_skill_move"
	}
	questionCrashDatabase(t, home, `CREATE TRIGGER interrupt_skill_move_settlement
		`+cut+` BEGIN SELECT test_skill_lifecycle_crash(); END`)
	result := callSkillMove(t.Context(), runtime, request, skillMoveCrashKey)
	if point == skillMoveBeforeRename && result.Receipt != nil && errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
		os.Exit(commandCrashExit)
	}
	t.Fatalf("receipt cutpoint was not reached: %v", result.Failure)
}

func TestSkillLifecycleAcknowledgementSurvivesAbruptProcessExit(t *testing.T) {
	for _, test := range []struct {
		name            string
		method, reverse protocol.SkillState
	}{
		{"archive", protocol.SkillArchived, protocol.SkillActive},
		{"restore", protocol.SkillActive, protocol.SkillArchived},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, destination := crashSkillMove(t, test.method, skillMoveBeforeReceipt)
			endpoint := restartAfterSkillMove(t)
			if result := callSkillMove(t.Context(), endpoint, skillMoveQuery(endpoint, skillMoveCrashName, test.reverse), fixtureCommandKey("reverse-skill-move")); result.Failure != nil {
				t.Fatalf("later move before replay: %v", result.Failure)
			}
			if result := callSkillMove(t.Context(), endpoint, originalMove(t), skillMoveCrashKey); result.Failure != nil || result.Value.(*protocol.ManagedSkill).State != test.method {
				t.Fatalf("original %s acknowledgement: %+v, %v", test.method, result.Value, result.Failure)
			}
			assertSkillMoveLocation(t, source, destination, skillMoveCrashResource)
		})
	}
}

func TestSkillMoveReceiptRefusesAnIdenticallyNamedReplacement(t *testing.T) {
	source, destination := crashSkillMove(t, protocol.SkillArchived, skillMoveBeforeReceipt)
	retained := filepath.Join(os.Getenv("FLAME_HOME"), "retained-original")
	if err := os.Rename(destination, retained); err != nil {
		t.Fatal(err)
	}
	const otherResource = "different authored resource"
	writeSkillMoveFixture(t, destination, otherResource)
	endpoint := restartAfterSkillMove(t)
	for _, key := range []string{skillMoveCrashKey, fixtureCommandKey("new-skill-archive")} {
		result := callSkillMove(t.Context(), endpoint, originalMove(t), key)
		if !errors.Is(result.Failure, protocol.ErrSourceChanged) {
			t.Fatalf("archive acknowledges the replacement for %q: %v", key, result.Failure)
		}
	}
	assertSkillMoveLocation(t, destination, source, otherResource)
	if got, err := os.ReadFile(filepath.Join(retained, "resources", "reference.txt")); err != nil || string(got) != skillMoveCrashResource {
		t.Fatalf("retained original resource = %q, %v", got, err)
	}
}

func TestSkillMoveRecoversOnlyAnUnchangedSourceAfterAbruptProcessExit(t *testing.T) {
	for _, test := range []struct {
		name   string
		change bool
	}{
		{name: "unchanged"},
		{name: "edited", change: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, destination := crashSkillMove(t, protocol.SkillArchived, skillMoveBeforeRename)
			if test.change {
				if err := os.WriteFile(filepath.Join(source, skillspec.FileName), []byte(skillMoveCrashDocument+"New revision.\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			endpoint := restartAfterSkillMove(t)
			result := callSkillMove(t.Context(), endpoint, originalMove(t), skillMoveCrashKey)
			if test.change {
				if !errors.Is(result.Failure, protocol.ErrSourceChanged) {
					t.Fatalf("edited source acknowledged: %v", result.Failure)
				}
				assertSkillMoveLocation(t, source, destination, skillMoveCrashResource)
				return
			}
			if result.Failure != nil {
				t.Fatalf("unchanged source did not resume: %v", result.Failure)
			}
			assertSkillMoveLocation(t, destination, source, skillMoveCrashResource)
		})
	}
}

func TestPendingSkillMoveCannotFollowItsBundleToAnotherLibrary(t *testing.T) {
	for _, point := range []string{skillMoveBeforeRename, skillMoveBeforeReceipt} {
		t.Run(point, func(t *testing.T) {
			source, destination := crashSkillMove(t, protocol.SkillArchived, point)
			library := filepath.Dir(source)
			original := filepath.Join(filepath.Dir(library), "original")
			if err := os.Rename(library, original); err != nil {
				t.Fatal(err)
			}
			present, absent := source, destination
			if point == skillMoveBeforeReceipt {
				present, absent = destination, source
			}
			if err := os.MkdirAll(filepath.Dir(present), 0o700); err != nil {
				t.Fatal(err)
			}
			relative, err := filepath.Rel(library, present)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(original, relative), present); err != nil {
				t.Fatal(err)
			}
			r := restartAfterSkillMove(t)
			result := callSkillMove(t.Context(), r, originalMove(t), skillMoveCrashKey)
			if !errors.Is(result.Failure, protocol.ErrSourceChanged) {
				t.Errorf("different library acknowledged: %v", result.Failure)
			}
			assertSkillMoveLocation(t, present, absent, skillMoveCrashResource)
		})
	}
}

func TestSkillMoveRequiresCallerIdentity(t *testing.T) {
	for _, method := range []protocol.SkillState{protocol.SkillArchived, protocol.SkillActive} {
		t.Run(string(method), func(t *testing.T) {
			home := disttest.TempDirectory(t)
			t.Setenv("FLAME_HOME", home)
			source := filepath.Join(home, "skills", skillMoveCrashName)
			destination := filepath.Join(home, "skills", "_archive", skillMoveCrashName)
			if method == protocol.SkillActive {
				source, destination = destination, source
			}
			writeSkillMoveFixture(t, source, skillMoveCrashResource)
			runtime := restartAfterSkillMove(t)
			result := callSkillMove(t.Context(), runtime, skillMoveQuery(runtime, skillMoveCrashName, method), "")
			if !errors.Is(result.Failure, protocol.ErrInvalidParams) {
				t.Errorf("%s without a key = %+v, %v; want invalid params", method, result.Value, result.Failure)
			}
			assertSkillMoveLocation(t, source, destination, skillMoveCrashResource)
		})
	}
}

func TestSkillMoveReadsOnlyTheReviewedDocument(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	library := filepath.Join(home, "skills")
	source := filepath.Join(library, skillMoveCrashName)
	destination := filepath.Join(library, "_archive", skillMoveCrashName)
	writeSkillMoveFixture(t, source, skillMoveCrashResource)
	r := restartAfterSkillMove(t)
	request := skillMoveQuery(r, skillMoveCrashName, protocol.SkillArchived)
	if err := os.MkdirAll(filepath.Join(library, "other", skillspec.FileName), 0o700); err != nil {
		t.Fatal(err)
	}
	result := callSkillMove(t.Context(), r, request, skillMoveCrashKey)
	if result.Failure != nil {
		t.Fatalf("an unrelated document blocked the archive: %v", result.Failure)
	}
	assertSkillMoveLocation(t, destination, source, skillMoveCrashResource)
}

func TestSkillMoveSettlesOnlyItsOriginalRequest(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	source := filepath.Join(home, "skills", skillMoveCrashName)
	destination := filepath.Join(home, "skills", "_archive", skillMoveCrashName)
	writeSkillMoveFixture(t, source, skillMoveCrashResource)
	endpoint := restartAfterSkillMove(t)
	request := skillMoveQuery(endpoint, skillMoveCrashName, protocol.SkillArchived)
	allowReceipt := refuseCommandReceipt(t, home)
	result := callSkillMove(t.Context(), endpoint, request, skillMoveCrashKey)
	allowReceipt()
	if result.Receipt == nil || !errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("refused archive receipt: %v", result.Failure)
	}
	assertSkillMoveLocation(t, destination, source, skillMoveCrashResource)
	const restoreKey = "test-command-restore-after-refusal"
	restore := skillMoveQuery(endpoint, skillMoveCrashName, protocol.SkillActive)
	if result := callSkillMove(t.Context(), endpoint, restore, restoreKey); result.Receipt != nil || !errors.Is(result.Failure, protocol.ErrCommandProcessing) {
		t.Fatalf("a different key advanced the unsettled move: %+v, %v", result.Value, result.Failure)
	}
	assertSkillMoveLocation(t, destination, source, skillMoveCrashResource)
	if result := callSkillMove(t.Context(), endpoint, request, skillMoveCrashKey); result.Failure != nil {
		t.Fatalf("original archive receipt: %v", result.Failure)
	}
	if result := callSkillMove(t.Context(), endpoint, restore, restoreKey); result.Failure != nil {
		t.Fatalf("later restore with its original key: %v", result.Failure)
	}
	assertSkillMoveLocation(t, source, destination, skillMoveCrashResource)
}

func crashSkillMove(t *testing.T, method protocol.SkillState, point string) (source, destination string) {
	t.Helper()
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	source = filepath.Join(home, "skills", skillMoveCrashName)
	destination = filepath.Join(home, "skills", "_archive", skillMoveCrashName)
	if method == protocol.SkillActive {
		source, destination = destination, source
	}
	writeSkillMoveFixture(t, source, skillMoveCrashResource)
	testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), filepath.Join(home, "runner"))
	requireCrash(t, "TestSkillMoveCrashHelper", skillMoveCrashVariable+"="+string(method), skillMoveCutVariable+"="+point)
	questionCrashDatabase(t, home, "DROP TRIGGER interrupt_skill_move_settlement")
	if point == skillMoveBeforeRename {
		if err := os.Remove(filepath.Dir(destination)); err != nil {
			t.Fatal(err)
		}
		assertSkillMoveLocation(t, source, destination, skillMoveCrashResource)
	} else {
		assertSkillMoveLocation(t, destination, source, skillMoveCrashResource)
	}
	return source, destination
}

func restartAfterSkillMove(t *testing.T) *poMCPRuntime {
	t.Helper()
	home := os.Getenv("FLAME_HOME")
	runner := testsupport.NewProcessRunner(t, testsupport.CurrentDistribution(t), filepath.Join(home, "runner"))
	cfg := protocolRuntimeConfigWithRunner(t, openProtocolStores(t), newReplyStub("unused"), runner)
	cfg.skillsUserDir = filepath.Join(home, "skills")
	r := poMCPOpen(t, cfg)
	if len(r.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation]).Data) == 0 {
		poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
	}
	return r
}

func originalMove(t *testing.T) protocol.SetSkillStateRequest {
	t.Helper()
	var request protocol.SetSkillStateRequest
	data, err := os.ReadFile(filepath.Join(os.Getenv("FLAME_HOME"), "original-move.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	return request
}

func writeSkillMoveFixture(t *testing.T, directory, resource string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(directory, "resources"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, skillspec.FileName), []byte(skillMoveCrashDocument), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "resources", "reference.txt"), []byte(resource), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertSkillMoveLocation(t *testing.T, present, absent, resource string) {
	t.Helper()
	if content, err := os.ReadFile(filepath.Join(present, "resources", "reference.txt")); err != nil || string(content) != resource {
		t.Fatalf("resource at %s: %q, %v", present, content, err)
	}
	if _, err := os.Lstat(absent); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("previous directory still exists at %s: %v", absent, err)
	}
}

func callSkillMove(ctx context.Context, r *poMCPRuntime, request protocol.SetSkillStateRequest, key string) protocol.OperationResult {
	return r.Endpoint().Invoke(ctx, delivery.SkillsSetState, request, protocol.CommandOptions{IdempotencyKey: key})
}
