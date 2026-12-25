package skilllearning

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/skill"
	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	Reference   = "flame.skill-learning.v2"
	StaleReview = "stale_review"
)

// Draft is a document proposed for a library. Previous is the digest of the
// document that it revises, if any.
type Draft struct {
	Library       string               `json:"library"`
	Scope         skill.Scope          `json:"scope"`
	Skill         Skill                `json:"skill"`
	Origin        skill.ProposalOrigin `json:"origin"`
	SourceSession string               `json:"sourceSession"`
	Previous      string               `json:"previous,omitzero"`
}

// ReviewRef names a review by the command that proposed its draft.
type ReviewRef struct {
	Command string `json:"command"`
}

type Review struct {
	Draft  Draft              `json:"draft"`
	Status skill.ReviewStatus `json:"status"`
}

// ReviewFilter selects the reviews of two libraries, in every status unless it
// names one.
type ReviewFilter struct {
	Repository string             `json:"repository"`
	User       string             `json:"user"`
	Status     skill.ReviewStatus `json:"status,omitzero"`
}

type ReviewList struct {
	Reviews []ReviewRef `json:"reviews"`
}

var proposeMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Draft, ReviewRef], frame.MethodConfig{Name: "flame.skills/propose.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Open a review of a draft under its originating command. It replaces the open review of the same skill in the same library."})

func ProposeMethod() (frame.TypedMethod[Draft, ReviewRef], error) { return proposeMethod() }

var reviewsMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReviewFilter, ReviewList], frame.MethodConfig{Name: "flame.skills/reviews.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "List the reviews of the admitted libraries, including the decided ones."})

func ReviewsMethod() (frame.TypedMethod[ReviewFilter, ReviewList], error) { return reviewsMethod() }

var reviewMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReviewRef, Review], frame.MethodConfig{Name: "flame.skills/review.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read one review with its complete draft and the decision made on it."})

func ReviewMethod() (frame.TypedMethod[ReviewRef, Review], error) { return reviewMethod() }

var approveMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReviewRef, struct{}], frame.MethodConfig{Name: "flame.skills/approve.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Record a person's approval of an open review. The caller alone publishes the approved draft."})

func ApproveMethod() (frame.TypedMethod[ReviewRef, struct{}], error) { return approveMethod() }

var rejectMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReviewRef, struct{}], frame.MethodConfig{Name: "flame.skills/reject.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Record a person's rejection of an open review."})

func RejectMethod() (frame.TypedMethod[ReviewRef, struct{}], error) { return rejectMethod() }
