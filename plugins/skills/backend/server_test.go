package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

type learningBackend struct {
	exports map[string]frame.Service
	close   func()
}

// openLearning prepares the production unit in this process; host answers the
// backend's Runtime host calls.
func openLearning(t *testing.T, path string, host frame.Service) learningBackend {
	t.Helper()
	learner, err := openLearner(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	unit, err := newUnit(learner)
	if err != nil {
		t.Fatal(err)
	}
	lifetime := frame.NewLifetime(t.Context())
	var once sync.Once
	release := func() {
		once.Do(func() {
			_, closeErr := lifetime.Close(context.Background())
			if err := errors.Join(closeErr, learner.db.Close()); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(release)
	prepared, err := unit.Open(t.Context(), backend.Setup{Lifetime: lifetime, Host: host})
	if err != nil {
		t.Fatal(err)
	}
	return learningBackend{exports: prepared.Exports, close: release}
}

// learningHost answers model calls with reply and admits only run-tests.
func learningHost(t *testing.T, reply func() (*chat.Response, error)) frame.Service {
	t.Helper()
	model, modelErr := pluginsdk.ModelMethod()
	history, historyErr := skilllearning.ConversationMethod()
	admit, admitErr := skilllearning.AdmitMethod()
	if err := errors.Join(modelErr, historyErr, admitErr); err != nil {
		t.Fatal(err)
	}
	contract, err := frame.NewCapability(backend.HostReference, model.Method(), history.Method(), admit.Method())
	if err != nil {
		t.Fatal(err)
	}
	completion, completionErr := pluginsdk.ModelCallImplementation(func(context.Context, string, chat.Request) (*chat.Response, error) {
		return reply()
	})
	conversation, conversationErr := history.ImplementQuery(func(context.Context, struct{}) (skilllearning.Conversation, error) {
		return skilllearning.Conversation{MessageCount: 4, Transcript: "retained conversation"}, nil
	})
	admission, admissionErr := admit.ImplementQuery(func(_ context.Context, proposal skilllearning.Proposal) (skilllearning.Admission, error) {
		return skilllearning.Admission{Accepted: proposal.Skill.Name == "run-tests"}, nil
	})
	if err := errors.Join(completionErr, conversationErr, admissionErr); err != nil {
		t.Fatal(err)
	}
	host, err := frame.Implement(contract, completion, conversation, admission)
	if err != nil {
		t.Fatal(err)
	}
	return host
}

func learningInvocation(t *testing.T, id string, origin framecall.Origin) context.Context {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: id, Origin: origin, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "skills"}})
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func mineReceipt(ctx context.Context, b learningBackend, id string, run skilllearning.Run) (skilllearning.MineResult, error) {
	mine, err := skilllearning.MineMethod()
	if err != nil {
		return skilllearning.MineResult{}, err
	}
	admitted, err := framevalue.EncodeJSON(run)
	if err != nil {
		return skilllearning.MineResult{}, err
	}
	read, err := pluginsdk.ReceiptMethod()
	if err != nil {
		return skilllearning.MineResult{}, err
	}
	receipt, err := read.Query(ctx, b.exports[backend.ReceiptsExport], pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(id), Method: mine.Method().Name(), InputDigest: admitted.Digest()})
	if err != nil {
		return skilllearning.MineResult{}, err
	}
	return pluginsdk.DecodeReply[skilllearning.MineResult](receipt.Reply)
}

type learningReply struct {
	name string
	// lost fails the model call instead of replying.
	lost   bool
	finish chat.FinishReason
	text   string
	// failure is the retained reason of a reply that proposes no skill.
	failure string
}

var learningReplies = []learningReply{
	{name: "completed", finish: chat.FinishReasonStop, text: testSkill},
	{name: "response lost", lost: true, failure: pluginsdk.FailedCode},
	{name: "incomplete", finish: chat.FinishReasonLength, text: testSkill, failure: pluginsdk.FailedCode},
	{name: "refused", finish: chat.FinishReasonRefusal, text: testSkill, failure: pluginsdk.FailedCode},
	{name: "malformed document", finish: chat.FinishReasonStop, text: "```markdown\n" + testSkill, failure: refusalInvalidSkillDraft},
	{name: "malformed revision", finish: chat.FinishReasonStop, text: "REVISE: run-tests\ntrailing commentary", failure: refusalInvalidSkillDraft},
	{name: "blank", finish: chat.FinishReasonStop, text: " \n\t ", failure: refusalInvalidSkillDraft},
	{name: "invalid response", finish: chat.FinishReasonStop, text: "", failure: pluginsdk.FailedCode},
}

func TestLearningReceiptsSurviveRestartWithoutRepeatingModelCalls(t *testing.T) {
	mine, err := skilllearning.MineMethod()
	if err != nil {
		t.Fatal(err)
	}
	for _, reply := range learningReplies {
		t.Run(reply.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "learning.db")
			var modelCalls atomic.Int32
			host := learningHost(t, func() (*chat.Response, error) {
				modelCalls.Add(1)
				if reply.lost {
					return nil, errors.New("model reply lost")
				}
				message := chat.NewAssistantMessage(chat.NewTextPart(reply.text))
				return chat.NewResponse(&message, reply.finish, nil)
			})
			owner := openLearning(t, path, host)
			ctx := learningInvocation(t, "maintenance", extension.Automatic)
			run := skilllearning.Run{Library: "frozen-user-library", SessionID: "ses_receipt", ToolCalls: 8}
			for n := range 2 {
				if _, err := mine.Command(ctx, owner.exports[contribution], fmt.Sprintf("cadence-%d", n), run); err != nil {
					t.Fatal(err)
				}
			}
			value, err := mine.Command(ctx, owner.exports[contribution], "due", run)
			requireEnd := func(when string, result skilllearning.MineResult, err error) {
				t.Helper()
				if reply.failure == "" {
					if err != nil || result.Opened == nil || result.Opened.Review.Command != "due" || !reflect.DeepEqual(result, value) {
						t.Fatalf("%s = %+v, %v", when, result, err)
					}
					return
				}
				if refusal, refused := frame.RefusalOf(err); !refused || refusal.Code != reply.failure {
					t.Fatalf("%s did not end as %s: %v", when, reply.failure, err)
				}
			}
			requireEnd("first call", value, err)
			for range 2 {
				repeated, err := mine.Command(ctx, owner.exports[contribution], "due", run)
				requireEnd("repeated call", repeated, err)
			}
			owner.close()
			restarted := openLearning(t, path, host)
			repeated, err := mine.Command(ctx, restarted.exports[contribution], "due", run)
			requireEnd("call after restart", repeated, err)
			receipt, err := mineReceipt(ctx, restarted, "due", run)
			requireEnd("receipt after restart", receipt, err)
			if modelCalls.Load() != 1 {
				t.Fatalf("replayed model calls = %d", modelCalls.Load())
			}
			changed := skilllearning.Run{Library: "frozen-user-library", SessionID: "ses_other", ToolCalls: 8}
			if _, err := mine.Command(ctx, restarted.exports[contribution], "due", changed); err == nil {
				t.Fatal("same command accepted different input")
			}
		})
	}
}
