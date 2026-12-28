package pluginservices

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"

	frame "github.com/Tangerg/frame/sdk/go"
	skillspec "github.com/Tangerg/scope/skills"
	"github.com/samber/lo"
)

type userSkillDocuments interface {
	CurrentDocument(context.Context, string) (*skillspec.Skill, string, error)
}

type idleSkillArchive interface {
	ArchiveIdle(ctx context.Context, now, inactiveSince time.Time) ([]string, error)
}

// skillLibrary is the user's library as the chosen Skills provider reaches it.
type skillLibrary struct {
	governance *SkillGovernance
	documents  userSkillDocuments
	archive    idleSkillArchive
}

func SkillLibraryImplementations(governance *SkillGovernance, documents userSkillDocuments, archive idleSkillArchive) ([]frame.Implementation, error) {
	if governance == nil || lo.IsNil(documents) || lo.IsNil(archive) {
		return nil, errors.New("skill library: governance, documents and archive are required")
	}
	read, readErr := skillprovider.ReadUserSkillMethod()
	admit, admitErr := skillprovider.AdmitDraftMethod()
	archiveIdle, archiveErr := skillprovider.ArchiveIdleMethod()
	if err := errors.Join(readErr, admitErr, archiveErr); err != nil {
		return nil, err
	}
	library := skillLibrary{governance: governance, documents: documents, archive: archive}
	reading, readErr := read.ImplementQuery(library.read)
	admitting, admitErr := admit.ImplementQuery(library.admit)
	archiving, archiveErr := archiveIdle.ImplementCommand(library.archiveIdle)
	return []frame.Implementation{reading, admitting, archiving}, errors.Join(readErr, admitErr, archiveErr)
}

// requireChosen admits only the plugin that the user chose for Skills.
func (l skillLibrary) requireChosen(ctx context.Context) error {
	chosen, err := l.governance.calls.role(ctx, l.governance.contract)
	if err != nil {
		return err
	}
	caller, managed := operation.ActorFrom(ctx)
	if chosen.Availability != plugin.Available || !managed || caller.InstallationID() != chosen.Source.Installation {
		return &frame.Refusal{Code: skillprovider.NotChosen, Message: "the user has not chosen this plugin for Skills"}
	}
	return nil
}

func (l skillLibrary) read(ctx context.Context, request skillprovider.UserSkillRequest) (skillprovider.UserSkill, error) {
	if err := l.requireChosen(ctx); err != nil {
		return skillprovider.UserSkill{}, err
	}
	current, revision, err := l.documents.CurrentDocument(ctx, request.Name)
	if errors.Is(err, skillspec.ErrSkillNotFound) || errors.Is(err, skillspec.ErrInvalidSkill) {
		return skillprovider.UserSkill{}, nil
	}
	if err != nil {
		return skillprovider.UserSkill{}, err
	}
	return skillprovider.UserSkill{Revision: revision, Skill: &skillprovider.Skill{
		Name: current.Name, Description: current.Description, Instructions: current.Instructions,
	}}, nil
}

func (l skillLibrary) admit(ctx context.Context, draft skillprovider.Draft) (struct{}, error) {
	if err := l.requireChosen(ctx); err != nil {
		return struct{}{}, err
	}
	if draft.Repository != "" {
		return struct{}{}, unpublishable("only drafts for the user's library can be checked")
	}
	proposal := draftProposal(draft)
	if err := proposal.Validate(); err != nil {
		return struct{}{}, unpublishable(err.Error())
	}
	err := l.governance.files.Admit(ctx, session.Workspace{}, proposal)
	if errors.Is(err, skills.ErrConflict) || errors.Is(err, skills.ErrProposalChanged) {
		err = unpublishable(err.Error())
	}
	return struct{}{}, err
}

func unpublishable(reason string) error {
	return &frame.Refusal{Code: skillprovider.UnpublishableDraft, Message: reason}
}

func (l skillLibrary) archiveIdle(ctx context.Context, _ string, idle skillprovider.IdleSkills) (struct{}, error) {
	if err := l.requireChosen(ctx); err != nil {
		return struct{}{}, err
	}
	archived, err := l.archive.ArchiveIdle(ctx, time.Now(), idle.InactiveSince)
	if len(archived) != 0 {
		l.governance.changed()
	}
	return struct{}{}, err
}
