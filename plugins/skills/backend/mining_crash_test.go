package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/skilllearning"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const miningCrashExit = 93
const miningCrashPhase = "FLAME_TEST_MINING_CRASH_PHASE"
const miningCrashDB = "FLAME_TEST_MINING_CRASH_DB"

// miningCrashPoint places the helper's exit around the mining transaction commit.
type miningCrashPoint string

const (
	noMiningCrash           miningCrashPoint = ""
	crashBeforeMiningCommit miningCrashPoint = "before-commit"
	crashAfterMiningCommit  miningCrashPoint = "after-commit"
)

func TestMiningCrashAtomicallyPreservesProposalAndOriginalReceipt(t *testing.T) {
	method, err := skilllearning.MineMethod()
	if err != nil {
		t.Fatal(err)
	}
	run := skilllearning.Run{Library: "captured-user-library", SessionID: "ses_source", ToolCalls: 8}
	input, err := framevalue.EncodeJSON(run)
	if err != nil {
		t.Fatal(err)
	}
	const id = "original-mining-command"
	result := skilllearning.MineResult{Proposal: &skilllearning.Proposal{Skill: skilllearning.Skill{Name: "captured", Description: "Check the workspace.", Instructions: "Run the checks."}}}
	if phase := miningCrashPoint(os.Getenv(miningCrashPhase)); phase != noMiningCrash {
		l, err := openLearner(t.Context(), os.Getenv(miningCrashDB))
		if err != nil {
			t.Fatal(err)
		}
		cmd, _, err := pluginstorage.AdmitCommand(t.Context(), l.db, method.Name(), id, input, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = pluginstorage.CompleteExternalCommand(t.Context(), cmd, nil, func(ctx context.Context) (pluginstorage.CommandPlan[skilllearning.MineResult], error) {
			persist, err := l.prepareMined(ctx, id, run, result)
			if err != nil {
				return pluginstorage.CommandPlan[skilllearning.MineResult]{}, err
			}
			return pluginstorage.NewCommandPlan(result, func(ctx context.Context) error {
				if err := persist(ctx); err != nil {
					return err
				}
				if phase == crashBeforeMiningCommit {
					os.Exit(miningCrashExit)
				}
				return nil
			})
		})
		if err != nil {
			t.Fatal(err)
		}
		os.Exit(miningCrashExit)
	}
	for _, phase := range []miningCrashPoint{crashBeforeMiningCommit, crashAfterMiningCommit} {
		t.Run(string(phase), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "skills.db")
			child := exec.Command(os.Args[0], "-test.run=^TestMiningCrashAtomicallyPreservesProposalAndOriginalReceipt$")
			child.Env = append(os.Environ(), miningCrashPhase+"="+string(phase), miningCrashDB+"="+path)
			out, err := child.CombinedOutput()
			e, ok := errors.AsType[*exec.ExitError](err)
			if !ok || e.ExitCode() != miningCrashExit {
				t.Fatalf("child did not crash at boundary: %s %v", out, err)
			}
			l, err := openLearner(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer l.db.Close()
			pending, err := (reviewQueue{db: l.db}).pending(t.Context(), skilllearning.Libraries{User: run.Library})
			if err != nil {
				t.Fatal(err)
			}
			command, reply, err := pluginstorage.AdmitCommand(t.Context(), l.db, method.Name(), id, input, func(context.Context) error { t.Fatal("recovery repeated mining admission"); return nil })
			if err != nil {
				t.Fatal(err)
			}
			if phase == crashBeforeMiningCommit {
				if len(reply) != 0 || command == nil || command.NewlyAdmitted() || len(pending.Proposals) != 0 {
					t.Fatal("uncommitted mining exposed a proposal or authorized a second model call")
				}
				return
			}
			got, err := pluginmcp.DecodeReply[skilllearning.MineResult](reply)
			if err != nil || got.Proposal == nil || *got.Proposal != *result.Proposal || len(pending.Proposals) != 1 || pending.Proposals[0].Command != id {
				t.Fatalf("original receipt and queue diverged: %+v %+v %v", pending, got, err)
			}
		})
	}
}
