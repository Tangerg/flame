package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/skill"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	skillspec "github.com/Tangerg/scope/skills"
)

const (
	complexRunToolCalls         = 8
	complexRunsPerAttempt       = 3
	maxDocumentTokens     int64 = 4096
)

const complexRunsSchema = `CREATE TABLE IF NOT EXISTS complex_runs (
		session TEXT PRIMARY KEY,
		runs INTEGER NOT NULL CHECK(runs > 0)
	)`

const refusalInvalidSkillDraft = "invalid_skill_draft"

// learner proposes a skill when the complex Runs of a Session have earned an
// attempt at one.
type learner struct {
	db      framesqlite.Database
	setup   backend.Setup
	library skillprovider.Library
	model   chatclient.Client
	reviews protocol.Source
}

// lesson is what a completed Run leaves behind. It counts the complex Runs of
// the Session since its last attempt, and an attempt ends with a draft, with
// nothing worth proposing or with its failure.
type lesson struct {
	complexRuns int
	draft       *skillprovider.Draft
	failure     error
}

func (l learner) complete(ctx context.Context, invocation frame.Invocation, completed runmaintenance.CompletedRun) (struct{}, error) {
	proposed := false
	ended, err := pluginstorage.InvokeAfter(ctx, l.db, invocation, nil, func(ctx context.Context) (lesson, error) {
		return l.learn(ctx, completed)
	}, func(ctx context.Context, learned lesson) (pluginstorage.CommandPlan[struct{}], error) {
		proposed = learned.draft != nil
		return l.retain(ctx, invocation.CommandID(), completed.SessionID, learned)
	})
	if err == nil && proposed {
		if err := l.setup.Announce(ctx, l.reviews); err != nil {
			slog.WarnContext(ctx, "skills: announce a new proposal", "error", err)
		}
	}
	return ended, err
}

func (l learner) learn(ctx context.Context, completed runmaintenance.CompletedRun) (lesson, error) {
	var learned lesson
	err := l.db.Read(ctx, func(reader framesqlite.Reader) error {
		err := reader.QueryRowContext(ctx, `SELECT runs FROM complex_runs WHERE session=?`, completed.SessionID).Scan(&learned.complexRuns)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return lesson{}, err
	}
	if completed.ToolCalls >= complexRunToolCalls {
		learned.complexRuns++
	}
	if learned.complexRuns < complexRunsPerAttempt {
		return learned, nil
	}
	draft, failure := l.mine(ctx, completed.SessionID)
	return lesson{draft: draft, failure: failure}, nil
}

// retain keeps the end of an attempt together with the count that it used up.
func (l learner) retain(ctx context.Context, command, session string, learned lesson) (pluginstorage.CommandPlan[struct{}], error) {
	count := func(ctx context.Context) error {
		connection := l.db.Executor(ctx)
		if learned.complexRuns == 0 {
			_, err := connection.ExecContext(ctx, `DELETE FROM complex_runs WHERE session=?`, session)
			return err
		}
		_, err := connection.ExecContext(ctx, `INSERT INTO complex_runs(session,runs) VALUES(?,?) ON CONFLICT(session) DO UPDATE SET runs=excluded.runs`, session, learned.complexRuns)
		return err
	}
	if learned.failure != nil {
		return pluginstorage.NewFailurePlan[struct{}](pluginsdk.Failed(learned.failure), count)
	}
	if learned.draft == nil {
		return pluginstorage.NewCommandPlan(struct{}{}, count)
	}
	open, err := (reviewStore{db: l.db}).prepareOpen(ctx, skillprovider.ReviewRef{Command: command}, *learned.draft)
	if refusal, refused := frame.RefusalOf(err); refused {
		return pluginstorage.NewFailurePlan[struct{}](refusal, count)
	}
	if err != nil {
		return pluginstorage.CommandPlan[struct{}]{}, err
	}
	return pluginstorage.NewCommandPlan(struct{}{}, func(ctx context.Context) error {
		if err := open(ctx); err != nil {
			return err
		}
		return count(ctx)
	})
}

// mine returns no draft when the conversation taught nothing new.
func (l learner) mine(ctx context.Context, sessionID string) (*skillprovider.Draft, error) {
	chosen, err := l.chosen(ctx)
	if err != nil || !chosen {
		return nil, err
	}
	conversation, err := pluginsdk.ReadConversation(ctx, l.setup.Host, sessionID)
	if err != nil || conversation.Transcript == "" {
		return nil, err
	}
	document, err := l.ask(ctx, skillMinerPrompt, conversation.Transcript)
	if err != nil || noSkill(document) {
		return nil, err
	}
	name, revision := strings.CutPrefix(strings.TrimSpace(document), revisionMarker)
	name = strings.TrimSpace(name)
	var previous string
	if revision {
		document, previous, err = l.revise(ctx, name, conversation.Transcript)
		if err != nil || noSkill(document) {
			return nil, err
		}
	}
	learned, err := skillspec.Parse([]byte(strings.TrimSpace(document)))
	if err == nil && revision {
		err = learned.ValidateFor(name)
	}
	if err != nil {
		return nil, invalidDraft(err)
	}
	draft := skillprovider.Draft{
		Skill:  skillprovider.Skill{Name: learned.Name, Description: learned.Description, Instructions: learned.Instructions},
		Origin: skill.Mined, SourceSession: sessionID, Previous: previous,
	}
	if err := l.library.Admit(ctx, draft); err != nil {
		return nil, err
	}
	return &draft, nil
}

// chosen spares the user model calls for a proposal that no one would see.
func (l learner) chosen(ctx context.Context) (bool, error) {
	roles, err := l.setup.Runtime.ListRoles(ctx, protocol.ListRolesRequest{Role: skillprovider.Reference})
	if err != nil {
		return false, err
	}
	for _, role := range roles.Data {
		if role.Resolved != nil && role.Resolved.InstallationID == l.setup.Installation {
			return true, nil
		}
	}
	return false, nil
}

// revise declines when the library has no such skill.
func (l learner) revise(ctx context.Context, name, transcript string) (document, previous string, err error) {
	if err := skillspec.ValidateName(name); err != nil {
		return "", "", invalidDraft(err)
	}
	current, err := l.library.Read(ctx, name)
	if err != nil {
		return "", "", err
	}
	if current.Skill == nil {
		return declineSkill, "", nil
	}
	input := "Current SKILL.md:\n---\nname: " + current.Skill.Name + "\ndescription: " + current.Skill.Description + "\n---\n" + current.Skill.Instructions + "\n\nConversation:\n" + transcript
	document, err = l.ask(ctx, skillRevisePrompt, input)
	return document, current.Revision, err
}

func (l learner) ask(ctx context.Context, instructions, input string) (string, error) {
	return l.model.Output(ctx, &chat.Request{
		Messages: []chat.Message{chat.NewSystemMessage(instructions), chat.NewUserMessage(chat.NewTextPart(input))},
		Options:  chat.Options{MaxOutputTokens: new(maxDocumentTokens)},
	}, chatclient.Text())
}

func invalidDraft(cause error) error {
	return &frame.Refusal{Code: refusalInvalidSkillDraft, Message: strings.ToValidUTF8("skill learning: the model returned an invalid skill document: "+cause.Error(), "\uFFFD")}
}

func noSkill(document string) bool {
	return strings.EqualFold(strings.TrimSpace(document), declineSkill)
}
