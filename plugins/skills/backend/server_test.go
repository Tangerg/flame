package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/skilllearning"
	"github.com/Tangerg/flame/packages/go-sdk/scopewire"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
)

func connectLearning(t *testing.T, path string) (*sdk.ClientSession, *pluginmcp.Binding, func()) {
	t.Helper()
	learner, err := openLearner(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	server, err := newServer(learner)
	if err != nil {
		t.Fatal(err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "skill-learning-test", Version: "1"}, nil)
	if err := pluginmcp.RegisterClient(client); err != nil {
		t.Fatal(err)
	}
	a, b := sdk.NewInMemoryTransports()
	connection, err := server.Connect(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			if err := errors.Join(session.Close(), connection.Close(), learner.db.Close()); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(release)
	contract, err := skilllearning.Contract()
	if err != nil {
		t.Fatal(err)
	}
	exported, err := pluginmcp.ResolveCapability(t.Context(), session, "skill-learning", contract)
	if err != nil {
		t.Fatal(err)
	}
	mine, err := skilllearning.MineMethod()
	if err != nil {
		t.Fatal(err)
	}
	method, err := exported.Method(mine.Name())
	if err != nil {
		t.Fatal(err)
	}
	return session, method, release
}

func learningInvocation(t *testing.T, id string) context.Context {
	t.Helper()
	ctx, err := pluginmcp.WithInvocation(t.Context(), framecall.Invocation{ID: id, Origin: extension.Automatic, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "skills"}})
	if err != nil {
		t.Fatal(err)
	}
	return ctx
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
	for _, reply := range learningReplies {
		t.Run(reply.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "learning.db")
			session, mine, closeBackend := connectLearning(t, path)
			callbacks := pluginmcp.NewCallbacks()
			t.Cleanup(func() { _ = callbacks.Close() })
			if err := callbacks.AdmitSession(session); err != nil {
				t.Fatal(err)
			}
			var modelCalls atomic.Int32
			model, err := pluginsdk.NewModelCallback(func(context.Context, pluginmcp.Command[scopewire.Request]) (*chat.Response, error) {
				modelCalls.Add(1)
				if reply.lost {
					return nil, errors.New("model reply lost")
				}
				message := chat.NewAssistantMessage(chat.NewTextPart(reply.text))
				return chat.NewResponse(&chat.Output{Message: &message, FinishReason: reply.finish}, nil)
			})
			if err != nil {
				t.Fatal(err)
			}
			historyMethod, err := skilllearning.ConversationMethod()
			if err != nil {
				t.Fatal(err)
			}
			history, err := pluginmcp.NewCallback(historyMethod, nil, func(context.Context, pluginmcp.Command[struct{}]) (skilllearning.Conversation, error) {
				return skilllearning.Conversation{MessageCount: 4, Transcript: "retained conversation"}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			admitMethod, err := skilllearning.AdmitMethod()
			if err != nil {
				t.Fatal(err)
			}
			admit, err := pluginmcp.NewCallback(admitMethod, nil, func(_ context.Context, cmd pluginmcp.Command[skilllearning.Proposal]) (skilllearning.Admission, error) {
				return skilllearning.Admission{Accepted: cmd.Input.Skill.Name == "run-tests"}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			ctx := learningInvocation(t, "maintenance")
			grant, release, err := callbacks.Open(ctx, session, pluginmcp.CallbackLimits{MaxRequestBytes: skilllearning.MaxCallbackBytes, MaxResponseBytes: skilllearning.MaxCallbackBytes}, model, history, admit)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			metadata, err := pluginmcp.CallbackMetadata(grant)
			if err != nil {
				t.Fatal(err)
			}
			input, err := framevalue.EncodeJSON(skilllearning.Run{Library: "frozen-user-library", SessionID: "ses_receipt", ToolCalls: 8})
			if err != nil {
				t.Fatal(err)
			}
			for n := range 2 {
				if _, err := mine.Invoke(ctx, pluginmcp.CommandID(fmt.Sprintf("cadence-%d", n)), input); err != nil {
					t.Fatal(err)
				}
			}
			value, err := mine.InvokeWithMetadata(ctx, "due", input, metadata)
			complete := reply.settles == proposedDraft
			invalidDraft := reply.settles == refusedDraft
			if complete != (err == nil) {
				t.Fatalf("mining outcome = %s, %v", value.Bytes(), err)
			}
			if invalidDraft {
				var refusal *framecall.Refusal
				if !errors.As(err, &refusal) || refusal.Code != "invalid_skill_draft" {
					t.Fatalf("malformed draft did not settle as a refusal: %v", err)
				}
			}
			if complete {
				var result skilllearning.MineResult
				if err := json.Unmarshal(value.Bytes(), &result); err != nil || result.Proposal == nil || result.Proposal.Skill.Name != "run-tests" {
					t.Fatalf("draft = %+v, %v", result, err)
				}
			}
			release()
			for range 2 {
				if repeated, err := mine.Invoke(ctx, "due", input); complete != (err == nil) || complete && repeated != value {
					t.Fatalf("repeated outcome = %s, %v", repeated.Bytes(), err)
				}
			}
			closeBackend()
			_, restarted, _ := connectLearning(t, path)
			if repeated, err := restarted.Invoke(ctx, "due", input); complete != (err == nil) || complete && repeated != value {
				t.Fatalf("restart outcome = %s, %v", repeated.Bytes(), err)
			}
			receipt, found, err := restarted.ReadReceipt(ctx, "due", input)
			if invalidDraft {
				var refusal *framecall.Refusal
				if !found || !errors.As(err, &refusal) || refusal.Code != "invalid_skill_draft" {
					t.Fatalf("malformed draft refusal was not retained after restart: found=%t, error=%v", found, err)
				}
			} else if err != nil || found != complete || complete && receipt != value {
				t.Fatalf("receipt = %s, %t, %v", receipt.Bytes(), found, err)
			}
			if modelCalls.Load() != 1 {
				t.Fatalf("replayed model calls = %d", modelCalls.Load())
			}
			changed, err := framevalue.EncodeJSON(skilllearning.Run{Library: "frozen-user-library", SessionID: "ses_other", ToolCalls: 8})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := restarted.Invoke(ctx, "due", changed); err == nil {
				t.Fatal("same command accepted different input")
			}
		})
	}
}
