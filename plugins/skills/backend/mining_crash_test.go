package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/skill"

	frame "github.com/Tangerg/frame/sdk/go"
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
	command, err := frame.NewCommandInvocation(id, method.Method().Name(), input)
	if err != nil {
		t.Fatal(err)
	}
	draft := skilllearning.Proposal{Skill: skilllearning.Skill{Name: "captured", Description: "Check the workspace.", Instructions: "Run the checks."}}.Draft(run)
	review := skilllearning.ReviewRef{Command: id}
	result := skilllearning.MineResult{Opened: &skilllearning.Mined{Review: review}}
	if phase := miningCrashPoint(os.Getenv(miningCrashPhase)); phase != noMiningCrash {
		l, err := openLearner(t.Context(), os.Getenv(miningCrashDB))
		if err != nil {
			t.Fatal(err)
		}
		_, err = pluginstorage.Invoke(t.Context(), l.db, command, nil, func(ctx context.Context) (pluginstorage.CommandPlan[skilllearning.MineResult], error) {
			persist, err := (reviewStore{db: l.db}).prepareOpen(ctx, review, draft)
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
			reviews := reviewStore{db: l.db}
			open, err := reviews.list(t.Context(), skilllearning.ReviewFilter{User: run.Library, Status: skill.Open})
			if err != nil {
				t.Fatal(err)
			}
			reply, admitted, err := pluginstorage.Receipts(l.db).Read(t.Context(), pluginsdk.ReceiptRequest{ID: id, Method: command.Member(), InputDigest: input.Digest()})
			if err != nil {
				t.Fatal(err)
			}
			if phase == crashBeforeMiningCommit {
				if admitted || len(open.Reviews) != 0 {
					t.Fatal("uncommitted mining exposed a review or a receipt")
				}
				return
			}
			got, err := pluginsdk.DecodeReply[skilllearning.MineResult](reply)
			if err != nil || got.Opened == nil || *got.Opened != *result.Opened || len(open.Reviews) != 1 || open.Reviews[0] != review {
				t.Fatalf("original receipt and reviews diverged: %+v %+v %v", open, got, err)
			}
			if kept, err := reviews.read(t.Context(), review); err != nil || kept.Draft != draft || kept.Status != skill.Open {
				t.Fatalf("mined review = %+v, %v", kept, err)
			}
		})
	}
}
