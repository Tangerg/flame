package skillprovider

import (
	"context"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/google/uuid"
)

const (
	// NotChosen refuses the library to a plugin that is not the provider the user
	// chose for Skills.
	NotChosen = "skill_provider_not_chosen"
	// UnpublishableDraft refuses a draft that Runtime would not publish even with
	// a person's approval.
	UnpublishableDraft = "unpublishable_draft"
)

// Library is the user's skill library as Runtime grants it to the chosen
// provider. Runtime alone writes its files.
type Library struct{ Host frame.Service }

type UserSkillRequest struct {
	Name string `json:"name"`
}

// UserSkill is an active skill and the digest of its document. It is empty
// while the library has no valid document of that name.
type UserSkill struct {
	Revision string `json:"revision,omitzero"`
	Skill    *Skill `json:"skill,omitzero"`
}

type IdleSkills struct {
	InactiveSince time.Time `json:"inactiveSince"`
}

var (
	readUserSkill = plugincontract.DeclareMethod(frame.NewTypedMethod[UserSkillRequest, UserSkill], frame.MethodConfig{Name: "flame.skills/read-user-skill.v1", Kind: frame.Query, Target: extension.ScopeCall, Description: "Read one active skill of the user's library."})
	admitDraft    = plugincontract.DeclareMethod(frame.NewTypedMethod[Draft, struct{}], frame.MethodConfig{Name: "flame.skills/admit-draft.v1", Kind: frame.Query, Target: extension.ScopeCall, Description: "Check that Runtime would publish a draft for the user's library once a person approves it."})
	archiveIdle   = plugincontract.DeclareMethod(frame.NewTypedMethod[IdleSkills, struct{}], frame.MethodConfig{Name: "flame.skills/archive-idle.v1", Kind: frame.Command, Target: extension.ScopeCall, Description: "Archive the agent-written skills of the user's library that nobody has used since a time."})
)

func ReadUserSkillMethod() (frame.TypedMethod[UserSkillRequest, UserSkill], error) {
	return readUserSkill()
}

func AdmitDraftMethod() (frame.TypedMethod[Draft, struct{}], error) { return admitDraft() }

func ArchiveIdleMethod() (frame.TypedMethod[IdleSkills, struct{}], error) { return archiveIdle() }

func (l Library) Read(ctx context.Context, name string) (UserSkill, error) {
	method, err := ReadUserSkillMethod()
	if err != nil {
		return UserSkill{}, err
	}
	return method.Query(ctx, l.Host, UserSkillRequest{Name: name})
}

func (l Library) Admit(ctx context.Context, draft Draft) error {
	method, err := AdmitDraftMethod()
	if err != nil {
		return err
	}
	_, err = method.Query(ctx, l.Host, draft)
	return err
}

// ArchiveIdle may be repeated: a skill that is already archived is not idle.
func (l Library) ArchiveIdle(ctx context.Context, inactiveSince time.Time) error {
	method, err := ArchiveIdleMethod()
	if err != nil {
		return err
	}
	_, err = method.Command(ctx, l.Host, uuid.NewString(), IdleSkills{InactiveSince: inactiveSince})
	return err
}
