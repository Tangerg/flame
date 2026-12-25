package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/skill"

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

func TestReviewsKeepTheirDraftAndDecision(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reviews.db")
	owner := openLearning(t, db, frame.Service{})
	propose, _ := skilllearning.ProposeMethod()
	approve, _ := skilllearning.ApproveMethod()
	reject, _ := skilllearning.RejectMethod()
	list, _ := skilllearning.ReviewsMethod()
	read, _ := skilllearning.ReviewMethod()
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
	if _, err := reviewCall(t, owner, approve, "decision", extension.Human, current); err != nil {
		t.Fatal(err)
	}
	owner.close()
	owner = openLearning(t, db, frame.Service{})
	if _, err := reviewCall(t, owner, reject, "withdraw", extension.Human, current); err == nil {
		t.Fatal("an approved proposal was rejected")
	}
	if _, err := reviewCall(t, owner, approve, "decision", extension.Human, current); err != nil {
		t.Fatalf("the repeated approval lost its answer: %v", err)
	}
	review, err := reviewCall(t, owner, read, "read", extension.Human, current)
	if err != nil || review.Draft != draft || review.Status != skill.Approved {
		t.Fatalf("approved review = %+v, %v", review, err)
	}
	draft.Skill.Instructions = "Check the sources again."
	next, err := reviewCall(t, owner, propose, "next", extension.Model, draft)
	if err != nil {
		t.Fatalf("a decided review still blocks the next one: %v", err)
	}
	for status, want := range map[skill.ReviewStatus][]skilllearning.ReviewRef{skill.Open: {next}, skill.Approved: {current}, skill.Rejected: {}} {
		reviews, err := reviewCall(t, owner, list, "list", extension.Human, skilllearning.ReviewFilter{Repository: draft.Library, Status: status})
		if err != nil || !slices.Equal(reviews.Reviews, want) {
			t.Fatalf("%s reviews = %+v, %v", status, reviews, err)
		}
	}
}
