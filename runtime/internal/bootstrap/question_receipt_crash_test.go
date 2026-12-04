package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

const (
	leftQuestion  = "Which value for the left branch?"
	rightQuestion = "Which value for the right branch?"
	leftAnswer    = "left value"
	rightAnswer   = "right value"
)

func acceptedQuestionModel() chat.Model {
	return delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		var task string
		var results []*chat.ToolResult
		for _, message := range request.Messages {
			if message.Role == chat.RoleUser {
				task = message.Text()
			}
			for _, part := range message.Parts {
				if part.ToolResult != nil {
					results = append(results, part.ToolResult)
				}
			}
		}
		var prompt, answer string
		switch {
		case strings.Contains(task, "question on the left"):
			prompt, answer = leftQuestion, leftAnswer
		case strings.Contains(task, "question on the right"):
			prompt, answer = rightQuestion, rightAnswer
		}
		if prompt != "" {
			if len(results) == 0 {
				return toolCallResponse(chat.ToolCall{ID: "question", Name: string(builtin.AskUser), Arguments: fmt.Sprintf(`{"questions":[{"question":%q}]}`, prompt)}), nil
			}
			if len(results) != 1 || len(results[0].Output.Content) != 1 || results[0].Output.Content[0].Text != answer {
				return nil, fmt.Errorf("question %q did not receive exactly its original answer", prompt)
			}
			return completedTextResponse(answer), nil
		}
		if len(results) == 0 {
			message := chat.NewAssistantMessage(
				chat.NewToolCallPart(chat.ToolCall{ID: "left", Name: string(builtin.DelegateTask), Arguments: `{"summary":"Left","instructions":"question on the left"}`}),
				chat.NewToolCallPart(chat.ToolCall{ID: "right", Name: string(builtin.DelegateTask), Arguments: `{"summary":"Right","instructions":"question on the right"}`}),
			)
			return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil)
		}
		if len(results) != 2 || results[0].IsError || results[1].IsError {
			return nil, errors.New("parent did not receive both child outcomes")
		}
		return completedTextResponse("completed"), nil
	})}
}

func TestAcceptedQuestionReceiptCrashHelper(t *testing.T) {
	phase := os.Getenv("FLAME_TEST_ACCEPTED_QUESTION_RECEIPTS")
	if phase == "" {
		return
	}
	want, err := strconv.Atoi(phase)
	if err != nil {
		t.Fatal(err)
	}
	if err := modernsqlite.RegisterScalarFunction("test_question_receipt_crash", 0, func(_ *modernsqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
		os.Exit(commandCrashExit)
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, acceptedQuestionModel()), home)
	defer host.Close()
	options := acceptedCommandOptions()
	options.RequestMeta.ClientCapabilities.InterruptTypes = []protocol.InterruptType{protocol.InterruptQuestion}
	options.RequestMeta.ClientCapabilities.Features = map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}}
	ctx := delivery.WithRequestMeta(t.Context(), options.RequestMeta)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "ask a question"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range events {
		if err != nil {
			t.Fatal(err)
		}
	}
	pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 2 {
		t.Fatalf("pending questions = %+v, %v", pending, err)
	}
	questionCrashDatabase(t, home, fmt.Sprintf(`CREATE TRIGGER question_receipt_crash BEFORE INSERT ON execution_tree_commits
		WHEN %s = %d BEGIN SELECT test_question_receipt_crash(); END`, committedAnswerCount, want))
	request := protocol.ResumeRunRequest{RunID: started.RunID}
	for _, question := range pending.Data[0].Interrupts {
		prompt := question.Payload.Question.Fields[0].Prompt
		var answer string
		switch prompt {
		case leftQuestion:
			answer = leftAnswer
		case rightQuestion:
			answer = rightAnswer
		default:
			t.Fatalf("unexpected question %q", prompt)
		}
		request.Responses = append(request.Responses, protocol.InterruptResponse{ItemID: question.ItemID, Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{answer}}}})
	}
	result := host.Endpoint().Invoke(ctx, delivery.RunsResume, request, options)
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	for _, err := range result.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("question receipt crash was not reached")
}

func questionCrashDatabase(t *testing.T, home, statement string) {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(t.Context(), statement)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestParallelQuestionsSurvivePartialAndCompleteAnswerDeliveryCrash(t *testing.T) {
	for _, count := range []int{1, 2} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAcceptedQuestionReceiptCrashHelper$")
			command.Env = testsupport.CrashHelperEnvironment(t, "FLAME_TEST_ACCEPTED_QUESTION_RECEIPTS="+strconv.Itoa(count))
			output, err := command.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != commandCrashExit {
				t.Fatalf("question receipt crash = %v\n%s", err, output)
			}
			questionCrashDatabase(t, home, `DROP TRIGGER question_receipt_crash`)
			stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = stores.Close() })
			bindings, err := stores.AcceptedContinuations.List(t.Context())
			if err != nil || len(bindings) != 1 {
				t.Fatalf("accepted continuation = %+v, %v", bindings, err)
			}
			accepted := bindings[0]
			host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, acceptedQuestionModel()), home)
			t.Cleanup(func() { _ = host.Close() })
			waitForProtocolRunTerminal(t, t.Context(), api, accepted.RootRunID().String())
			snapshot, err := api.GetSessionSnapshot(t.Context(), protocol.GetSessionSnapshotRequest{SessionID: accepted.SessionID.String(), IncludeDescendants: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(snapshot.Runs) != 3 {
				t.Fatalf("recovered tree has %d Runs, want 3", len(snapshot.Runs))
			}
			for _, value := range snapshot.Runs {
				if value.Outcome == nil || value.Outcome.Type != runoutcome.Completed {
					t.Errorf("recovered Run %s outcome = %+v", value.ID, value.Outcome)
				}
			}
			want := map[string]string{leftQuestion: leftAnswer, rightQuestion: rightAnswer}
			for _, item := range snapshot.Items {
				if item.Question == nil {
					continue
				}
				prompt, answers := item.Question.Fields[0].Prompt, item.Question.Answers
				answer, found := want[prompt]
				if !found || len(answers) != 1 || len(answers[0]) != 1 || answers[0][0] != answer {
					t.Errorf("recovered Question Item = %+v", item.Question)
				}
				delete(want, prompt)
			}
			if len(want) != 0 {
				t.Errorf("missing recovered questions: %v", want)
			}
		})
	}
}
