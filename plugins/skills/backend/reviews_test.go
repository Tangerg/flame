package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	"github.com/Tangerg/flame/sdk/go/skill"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// openProvider prepares the production unit in this process, without a host.
func openProvider(t *testing.T, path string) (provider frame.Service, closeProvider func()) {
	t.Helper()
	db, err := openDatabase(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	lifetime := frame.NewLifetime(t.Context())
	var once sync.Once
	closeProvider = func() {
		once.Do(func() {
			_, closeErr := lifetime.Close(context.Background())
			if err := errors.Join(closeErr, db.Close()); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(closeProvider)
	unit, err := newUnit(db)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := unit.Open(t.Context(), backend.Setup{Lifetime: lifetime})
	if err != nil {
		t.Fatal(err)
	}
	return prepared.Exports[providerContribution], closeProvider
}

// reviewCall issues command id, or queries when method is a query.
func reviewCall[P, R any](t *testing.T, provider frame.Service, method frame.TypedMethod[P, R], id string, origin framecall.Origin, p P) (R, error) {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{
		ID: id, Origin: origin, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "skills-owner"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if method.Method().Kind() == frame.Query {
		return method.Query(ctx, provider, p)
	}
	return method.Command(ctx, provider, id, p)
}

func TestReviewsKeepTheirDraftAndDecision(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reviews.db")
	owner, closeOwner := openProvider(t, db)
	propose, _ := skillprovider.ProposeMethod()
	approve, _ := skillprovider.ApproveMethod()
	reject, _ := skillprovider.RejectMethod()
	list, _ := skillprovider.ReviewsMethod()
	read, _ := skillprovider.ReviewMethod()
	draft := skillprovider.Draft{Repository: "captured-repository", Skill: skillprovider.Skill{Name: "check", Description: "Inspect the project sources", Instructions: "Read the repository."}, Origin: skill.Requested, SourceSession: "ses_parent"}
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
	closeOwner()
	owner, _ = openProvider(t, db)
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
	for status, want := range map[skill.ReviewStatus][]skillprovider.ReviewRef{skill.Open: {next}, skill.Approved: {current}, skill.Rejected: {}} {
		reviews, err := reviewCall(t, owner, list, "list", extension.Human, skillprovider.ReviewFilter{Repository: draft.Repository, Status: status})
		if err != nil || !slices.Equal(reviews.Reviews, want) {
			t.Fatalf("%s reviews = %+v, %v", status, reviews, err)
		}
	}
}
