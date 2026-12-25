package skilllearning

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/skill"

	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	MaxTranscriptBytes         = 2 << 20
	MaxModelInputBytes         = 512 << 10
	MaxModelOutputTokens int64 = 4096
	MaxModelCalls              = 2
	MaxCallbackBytes     int64 = 16 << 20
)

type Run struct {
	Library   string `json:"library"`
	SessionID string `json:"sessionId"`
	ToolCalls int64  `json:"toolCalls" jsonschema:"minimum=0"`
}

func (r Run) Validate() error {
	if r.Library == "" {
		return errors.New("skill learning: an admitted library is required")
	}
	if err := identity.ValidateSession(r.SessionID); err != nil {
		return err
	}
	if r.ToolCalls < 0 {
		return errors.New("skill learning: tool call count cannot be negative")
	}
	return nil
}

type Skill struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Instructions string `json:"instructions"`
}

// Proposal carries the digest of the document that it revises, if any.
type Proposal struct {
	Previous string `json:"previous,omitzero"`
	Skill    Skill  `json:"skill"`
}

// Mined is the review that a mining opened.
type Mined struct {
	Review  ReviewRef `json:"review"`
	Revises bool      `json:"revises"`
}

type MineResult struct {
	Opened *Mined `json:"opened,omitzero"`
}

type ArchiveRequest struct {
	Now time.Time `json:"now"`
}

type ArchiveAdvice struct {
	InactiveSince *time.Time `json:"inactiveSince,omitzero"`
}

func (a ArchiveAdvice) Validate(observedAt time.Time) error {
	if observedAt.IsZero() {
		return errors.New("skill learning: archive observation time is required")
	}
	if a.InactiveSince != nil && (a.InactiveSince.IsZero() || !a.InactiveSince.Before(observedAt)) {
		return errors.New("skill learning: archive cutoff must precede the captured observation")
	}
	return nil
}

type Conversation struct {
	MessageCount int64  `json:"messageCount" jsonschema:"minimum=0"`
	Transcript   string `json:"transcript"`
}

type ReadSkill struct {
	Name string `json:"name"`
}

type ReadResult struct {
	Revision string `json:"revision,omitzero"`
	Skill    *Skill `json:"skill,omitzero"`
}

var mineMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Run, MineResult], frame.MethodConfig{Name: "flame.skill-learning/mine.v2", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Mine a completed Run using bounded collaborators. Open a review of an admitted proposal under this command."})

func MineMethod() (frame.TypedMethod[Run, MineResult], error) { return mineMethod() }

var archiveMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ArchiveRequest, ArchiveAdvice], frame.MethodConfig{Name: "flame.skill-learning/archive.v2", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Return an optional absolute activity cutoff for the supplied observation time. The caller alone admits and commits archival."})

func ArchiveMethod() (frame.TypedMethod[ArchiveRequest, ArchiveAdvice], error) {
	return archiveMethod()
}

var conversationMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[struct{}, Conversation], frame.MethodConfig{Name: "flame.skill-learning/conversation.v1", Kind: frame.Query, Target: extension.ScopeCall, Description: "Read the committed conversation captured for this maintenance call."})

func ConversationMethod() (frame.TypedMethod[struct{}, Conversation], error) {
	return conversationMethod()
}

var readSkillMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ReadSkill, ReadResult], frame.MethodConfig{Name: "flame.skill-learning/read.v1", Kind: frame.Query, Target: extension.ScopeCall, Description: "Read one admitted current user skill before proposing its revision. Absent or invalid documents return no skill."})

func ReadSkillMethod() (frame.TypedMethod[ReadSkill, ReadResult], error) { return readSkillMethod() }

type Admission struct {
	Accepted bool `json:"accepted"`
}

var admitMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Proposal, Admission], frame.MethodConfig{Name: "flame.skill-learning/admit.v1", Kind: frame.Query, Target: extension.ScopeCall, Description: "Validate a mined proposal against the source and user library admitted for this mining call."})

func AdmitMethod() (frame.TypedMethod[Proposal, Admission], error) { return admitMethod() }

func (p Proposal) Draft(run Run) Draft {
	return Draft{Library: run.Library, Scope: skill.User, Skill: p.Skill, Origin: skill.Mined, SourceSession: run.SessionID, Previous: p.Previous}
}

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation},
	mineMethod, archiveMethod, proposeMethod, reviewsMethod, reviewMethod, approveMethod, rejectMethod, discoverMethod,
)

func Contract() (*plugincontract.Capability, error) { return published() }
