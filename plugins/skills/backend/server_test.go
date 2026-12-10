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
	contract, err := frame.NewCapability(backend.HostReference, model.Descriptor(), history.Descriptor(), admit.Descriptor())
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

func mineReceipt(ctx context.Context, b learningBackend, id string, run skilllearning.Run) (skilllearning.MineResult, bool, error) {
	mine, err := skilllearning.MineMethod()
	if err != nil {
		return skilllearning.MineResult{}, false, err
	}
	admitted, err := framevalue.EncodeJSON(run)
	if err != nil {
		return skilllearning.MineResult{}, false, err
	}
	read, err := pluginsdk.ReceiptMethod()
	if err != nil {
		return skilllearning.MineResult{}, false, err
	}
	receipt, err := read.Query(ctx, b.exports[backend.ReceiptsExport], pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(id), Method: mine.Method().Name(), InputDigest: admitted.Digest()})
	if err != nil || !receipt.Found {
		return skilllearning.MineResult{}, receipt.Found, err
	}
	result, err := pluginsdk.DecodeReply[skilllearning.MineResult](receipt.Reply)
	return result, true, err
}

// learningSettlement is how a mining command settles for one model reply.
type learningSettlement int

const (
	// unsettledDraft replies prove nothing, so the command fails without a receipt.
	unsettledDraft learningSettlement = iota
	proposedDraft
	// refusedDraft replies are well-formed but not a skill; the refusal is retained.
	refusedDraft
)

type learningReply struct {
	name string
	// lost fails the model call instead of replying.
	lost    bool
	finish  chat.FinishReason
	text    string
	settles learningSettlement
}

var learningReplies = []learningReply{
	{name: "completed", finish: chat.FinishReasonStop, text: testSkill, settles: proposedDraft},
	{name: "response lost", lost: true},
	{name: "incomplete", finish: chat.FinishReasonLength, text: testSkill},
	{name: "refused", finish: chat.FinishReasonRefusal, text: testSkill},
	{name: "malformed document", finish: chat.FinishReasonStop, text: "```markdown\n" + testSkill, settles: refusedDraft},
	{name: "malformed revision", finish: chat.FinishReasonStop, text: "REVISE: run-tests\ntrailing commentary", settles: refusedDraft},
	{name: "blank", finish: chat.FinishReasonStop, text: " \n\t ", settles: refusedDraft},
	{name: "invalid response", finish: chat.FinishReasonStop, text: ""},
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
				return chat.NewResponse(&chat.Output{Message: &message, FinishReason: reply.finish}, nil)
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
			complete := reply.settles == proposedDraft
			invalidDraft := reply.settles == refusedDraft
			if complete != (err == nil) {
				t.Fatalf("mining outcome = %+v, %v", value, err)
			}
			if invalidDraft {
				var refusal *frame.Refusal
				if !errors.As(err, &refusal) || refusal.Code != "invalid_skill_draft" {
					t.Fatalf("malformed draft did not settle as a refusal: %v", err)
				}
			}
			if complete && (value.Proposal == nil || value.Proposal.Skill.Name != "run-tests") {
				t.Fatalf("draft = %+v", value)
			}
			for range 2 {
				if repeated, err := mine.Command(ctx, owner.exports[contribution], "due", run); complete != (err == nil) || complete && !reflect.DeepEqual(repeated, value) {
					t.Fatalf("repeated outcome = %+v, %v", repeated, err)
				}
			}
			owner.close()
			restarted := openLearning(t, path, host)
			if repeated, err := mine.Command(ctx, restarted.exports[contribution], "due", run); complete != (err == nil) || complete && !reflect.DeepEqual(repeated, value) {
				t.Fatalf("restart outcome = %+v, %v", repeated, err)
			}
			receipt, found, err := mineReceipt(ctx, restarted, "due", run)
			if invalidDraft {
				var refusal *frame.Refusal
				if !found || !errors.As(err, &refusal) || refusal.Code != "invalid_skill_draft" {
					t.Fatalf("malformed draft refusal was not retained after restart: found=%t, error=%v", found, err)
				}
			} else if err != nil || found != complete || complete && !reflect.DeepEqual(receipt, value) {
				t.Fatalf("receipt = %+v, %t, %v", receipt, found, err)
			}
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
