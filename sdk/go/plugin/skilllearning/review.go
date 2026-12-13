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

type Draft struct {
	Library       string               `json:"library"`
	Scope         skill.Scope          `json:"scope"`
	Skill         Skill                `json:"skill"`
	Origin        skill.ProposalOrigin `json:"origin"`
	SourceSession string               `json:"sourceSession"`
	Revises       bool                 `json:"revises"`
	Previous      string               `json:"previous"`
}

type ReviewRef struct {
	Command string `json:"command"`
}
type Libraries struct {
	Repository string `json:"repository"`
	User       string `json:"user"`
}
type Queue struct {
	Proposals []ReviewRef `json:"proposals"`
}
type Permit struct {
	Decision string `json:"decision"`
}
type Publication struct {
	Proposal  ReviewRef `json:"proposal"`
	Permit    Permit    `json:"permit"`
	Published bool      `json:"published"`
}

var proposeMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Draft, ReviewRef], frame.MethodConfig{Name: "flame.skills/propose.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Stage a reviewed library draft under its immutable originating command."})

func ProposeMethod() (frame.TypedMethod[Draft, ReviewRef], error) { return proposeMethod() }

var queueMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Libraries, Queue], frame.MethodConfig{Name: "flame.skills/reviews.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "List outstanding proposal commands in the admitted libraries, including publications awaiting confirmation."})

func QueueMethod() (frame.TypedMethod[Libraries, Queue], error) { return queueMethod() }

var approveMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReviewRef, Permit], frame.MethodConfig{Name: "flame.skills/approve.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Record a human decision for the current proposal and retain its original publication permit."})

func ApproveMethod() (frame.TypedMethod[ReviewRef, Permit], error) { return approveMethod() }

var confirmMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Publication, struct{}], frame.MethodConfig{Name: "flame.skills/confirm.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Close the original publication after the authorized filesystem owner confirms publication or a definite precondition conflict."})

func ConfirmMethod() (frame.TypedMethod[Publication, struct{}], error) { return confirmMethod() }

var rejectMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReviewRef, struct{}], frame.MethodConfig{Name: "flame.skills/reject.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Withdraw an exact pending proposal before approval."})

func RejectMethod() (frame.TypedMethod[ReviewRef, struct{}], error) { return rejectMethod() }
