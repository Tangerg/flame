package main

import (
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// reviewCall issues command id, or queries when method is a query.
func reviewCall[P, R any](t *testing.T, b learningBackend, method frame.TypedMethod[P, R], id string, origin framecall.Origin, p P) (R, error) {
	t.Helper()
	ctx := learningInvocation(t, id, origin)
	if method.Method().Kind() == frame.Query {
		return method.Query(ctx, b.exports[contribution], p)
	}
	return method.Command(ctx, b.exports[contribution], id, p)
}

func TestReviewSurvivesRestartAndKeepsOriginalHumanPermit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reviews.db")
	owner := openLearning(t, db, frame.Service{})
	propose, _ := skilllearning.ProposeMethod()
	approve, _ := skilllearning.ApproveMethod()
	reject, _ := skilllearning.RejectMethod()
	confirm, _ := skilllearning.ConfirmMethod()
	queue, _ := skilllearning.QueueMethod()
	draft := skilllearning.Draft{Library: "captured-repository", Scope: "repository", Skill: skilllearning.Skill{Name: "check", Description: "Inspect the project sources", Instructions: "Read the repository."}, Origin: "requested", SourceSession: "ses_parent"}
	first, err := reviewCall(t, owner, propose, "initial", extension.Model, draft)
	if err != nil {
		t.Fatal(err)
	}
	draft.Skill.Instructions = "Run the scope checks."
	current, err := reviewCall(t, owner, propose, "replacement", extension.Model, draft)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reviewCall(t, owner, approve, "stale", extension.Human, first); err == nil {
		t.Fatal("stale proposal was approved")
	}
	if _, err := reviewCall(t, owner, approve, "unauthorized", extension.Model, current); err == nil {
		t.Fatal("model approved its own proposal")
	}
	permit, err := reviewCall(t, owner, approve, "decision", extension.Human, current)
	if err != nil || permit.Decision != "decision" {
		t.Fatalf("permit = %+v %v", permit, err)
	}
	owner.close()
	owner = openLearning(t, db, frame.Service{})
	if _, err := reviewCall(t, owner, reject, "withdraw", extension.Human, current); err == nil {
		t.Fatal("withdrawal lost an authorized but unsettled publication")
	}
	again, err := reviewCall(t, owner, approve, "resume", extension.Human, current)
	if err != nil || again != permit {
		t.Fatalf("restart rebound permit: %+v %v", again, err)
	}
	pending, err := reviewCall(t, owner, queue, "read", extension.Human, skilllearning.Libraries{Repository: draft.Library})
	if err != nil || len(pending.Proposals) != 1 || pending.Proposals[0] != current {
		t.Fatalf("recovered queue: %+v %v", pending, err)
	}
	publication := skilllearning.Publication{Proposal: current, Permit: permit, Published: true}
	if _, err := reviewCall(t, owner, confirm, "receipt", extension.Human, publication); err != nil {
		t.Fatal(err)
	}
	if _, err := reviewCall(t, owner, confirm, "receipt", extension.Human, publication); err != nil {
		t.Fatal(err)
	}
	pending, err = reviewCall(t, owner, queue, "reread", extension.Human, skilllearning.Libraries{Repository: draft.Library})
	if err != nil || len(pending.Proposals) != 0 {
		t.Fatalf("settled publication still pending: %+v %v", pending, err)
	}
}
