package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const instructionsSectionTitle = "Instructions"

type skillScreens struct {
	screenHost
	service Skills
	// offered are the skills that the agent can load in this workspace.
	offered        []protocol.Skill
	offeredChanged func()
}

func (s *skillScreens) follow() {
	workspace := s.session.Workspace
	s.tasks.application(offeredSkillsOperation,
		retry.UntilReached(func(ctx context.Context) (protocol.Discovered, error) {
			if !workspace.IsAvailable() {
				return protocol.Discovered{}, nil
			}
			return s.service.Discover(ctx, workspace.ID)
		}),
		func(discovered protocol.Discovered, err error) {
			if s.session.Workspace != workspace {
				return
			}
			if err != nil {
				warnFailed(s, "read the skills", err)
				return
			}
			s.offered = discovered.Data
			s.offeredChanged()
		},
	)
}

// registerCommands comes last, so that no skill of a project takes the name of a
// command.
func (s *skillScreens) registerCommands(catalog *commandCatalog) {
	for _, skill := range s.offered {
		if _, taken := catalog.lookup(skill.Name); taken {
			continue
		}
		if err := catalog.add(extensions.HostNamespace, extensions.CommandDescriptor{
			Name: skill.Name, Title: reading.OneLine(skill.Description), Category: commandCategorySkillUse,
			Arguments: extensions.Optional("[what to do]"),
		}, "", nil, nil); err != nil {
			s.Warn(err.Error())
		}
	}
}

func (s *skillScreens) ShowDiscoveredSkills(name string) {
	if name = strings.TrimSpace(name); name != "" {
		s.reader.show(s.skillDetailReaderQuery(name))
		return
	}
	s.reader.show(s.discoveredSkillsReaderQuery())
}

func (s *skillScreens) skillDetailReaderQuery(name string) *readerQuery {
	bound := s.session.Workspace
	return &readerQuery{subject: "the skill " + name, follows: followsTopic(protocol.TopicSkills), read: func(ctx context.Context) (readerDocument, error) {
		detail, err := s.service.InspectSkill(ctx, bound.ID, name)
		if err != nil {
			return readerDocument{}, err
		}
		return readerDocument{Title: detail.Name, Detail: string(detail.Scope) + format.Separator + detail.Digest, Sections: []toolSection{
			{Title: "Source", Style: toolSectionParagraph, Text: detail.Path},
			{Title: instructionsSectionTitle, Style: toolSectionParagraph, Text: detail.Instructions},
		}}, nil
	}}
}

func (s *skillScreens) discoveredSkillsReaderQuery() *readerQuery {
	bound := s.session.Workspace
	return &readerQuery{
		subject: "the skills",
		follows: followsTopic(protocol.TopicSkills),
		read: func(ctx context.Context) (readerDocument, error) {
			discovered, err := s.service.Discover(ctx, bound.ID)
			if err != nil {
				return readerDocument{}, err
			}
			return discoveredSkillsDocument(bound.Path, discovered), nil
		},
	}
}

func discoveredSkillsDocument(workspacePath string, catalog protocol.Discovered) readerDocument {
	document := readerDocument{Title: "Skills", Detail: workspacePath}
	if len(catalog.Data) == 0 {
		document = paragraphDocument(document.Title, document.Detail, []string{"No skills are discoverable for this workspace."})
	} else {
		table := factTable{columns: []factColumn{{}, {title: "Source"}, {title: "Description"}}}
		for _, skill := range catalog.Data {
			table.rows = append(table.rows, []string{skill.Name, string(skill.Scope), skill.Description})
		}
		document.Sections = []toolSection{table.section("")}
	}
	var problems []string
	for _, diagnostic := range catalog.Diagnostics {
		problems = append(problems, diagnostic.Name+": "+diagnostic.Detail)
	}
	if len(problems) > 0 {
		document.Sections = append(document.Sections, toolSection{Title: "Problems", Style: toolSectionParagraph, Text: strings.Join(problems, "\n")})
	}
	return document
}

func (s *skillScreens) ShowSkillProposals() {
	s.reader.show(s.skillProposalsReaderQuery())
}

func (s *skillScreens) skillProposalsReaderQuery() *readerQuery {
	bound := s.session.Workspace
	return &readerQuery{
		subject: "the skill proposals",
		follows: followsTopic(protocol.TopicSkills),
		read: func(ctx context.Context) (readerDocument, error) {
			proposals, err := s.service.Proposals(ctx, bound.ID)
			if err != nil {
				return readerDocument{}, err
			}
			return skillProposalsDocument(proposals), nil
		},
	}
}

func skillProposalsDocument(proposals []protocol.SkillProposal) readerDocument {
	if len(proposals) == 0 {
		return paragraphDocument("Skill proposals", "none pending", []string{"No Skill proposals are awaiting review."})
	}
	sections := make([]toolSection, 0, len(proposals)*2)
	for _, proposal := range proposals {
		provenance := string(proposal.Origin) + " · " + proposal.Author.InstallationID + "/" + proposal.Author.ContributionID + " · " + proposal.Digest
		if proposal.Revises {
			provenance += " · revises existing skill"
		}
		if proposal.SourceSessionID != "" {
			provenance += " · session " + shortIdentity(proposal.SourceSessionID)
		}
		sections = append(sections,
			toolSection{Title: proposalKey(proposal), Style: toolSectionParagraph, Text: proposal.Description + "\n" + provenance},
			toolSection{Title: instructionsSectionTitle, Style: toolSectionParagraph, Text: proposal.Instructions, Links: true},
		)
	}
	return readerDocument{Title: "Skill proposals", Detail: fmt.Sprintf("%d awaiting review", len(proposals)), Sections: sections}
}

func (s *skillScreens) ArchiveSkill(name string) error {
	return s.changeSkillState(wording{doing: "archiving the skill ", done: "archived the skill ", do: "archive the skill "}, name, protocol.SkillArchived)
}

func (s *skillScreens) RestoreSkill(name string) error {
	return s.changeSkillState(wording{doing: "restoring the skill ", done: "restored the skill ", do: "restore the skill "}, name, protocol.SkillActive)
}

func (s *skillScreens) changeSkillState(text wording, name string, state protocol.SkillState) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("a skill name is required")
	}
	started := s.tasks.announcing(s, text.doing+name).admissionMutation(skillOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, s.service.SetSkillState(ctx, name, state)
		},
		func(_ struct{}, err error) {
			if err != nil {
				warnFailed(s, text.do+name, err)
				return
			}
			s.Tell(text.done + name)
		},
	)
	if !started {
		return skillOperation.busy()
	}
	return nil
}

func proposalKey(p protocol.SkillProposal) string {
	return string(p.Scope) + "/" + p.Name + "@" + p.Version
}

type skillProposalVerdict protocol.SkillDecision

const (
	approveSkillProposal = skillProposalVerdict(protocol.SkillApprove)
	rejectSkillProposal  = skillProposalVerdict(protocol.SkillReject)
)

func (v skillProposalVerdict) title() string {
	if v == approveSkillProposal {
		return "Approve"
	}
	return "Reject"
}

func (v skillProposalVerdict) confirmation() string {
	if v == approveSkillProposal {
		return "Approve and publish"
	}
	return "Reject permanently"
}

func (v skillProposalVerdict) wording(name string) wording {
	proposal := "the skill proposal " + name
	if v == approveSkillProposal {
		return wording{doing: "approving " + proposal, done: "approved " + proposal, do: "approve " + proposal}
	}
	return wording{doing: "rejecting " + proposal, done: "rejected " + proposal, do: "reject " + proposal}
}

func (s *skillScreens) PrepareSkillProposalDecision(identity string, verdict skillProposalVerdict) error {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return errors.New("a proposal name, scope/name or scope/name@version is required")
	}
	bound := s.session.Workspace
	started := s.tasks.announcing(s, "loading the skill proposal "+identity).session(skillOperation,
		func(ctx context.Context) (protocol.SkillProposal, error) {
			proposals, err := s.service.Proposals(ctx, bound.ID)
			if err != nil {
				return protocol.SkillProposal{}, err
			}
			return resolveSkillProposal(proposals, identity)
		},
		func(decision protocol.SkillProposal, err error) {
			if err != nil {
				warnFailed(s, "load the skill proposal "+identity, err)
				return
			}
			s.confirmSkillProposalDecision(decision, verdict)
		},
	)
	if !started {
		return skillOperation.busy()
	}
	return nil
}

func resolveSkillProposal(proposals []protocol.SkillProposal, identity string) (protocol.SkillProposal, error) {
	matches := make([]protocol.SkillProposal, 0, 1)
	for _, proposal := range proposals {
		if proposalKey(proposal) == identity || string(proposal.Scope)+"/"+proposal.Name == identity || proposal.Name == identity {
			matches = append(matches, proposal)
		}
	}
	switch len(matches) {
	case 0:
		return protocol.SkillProposal{}, errors.New("there is no such proposal")
	case 1:
		return matches[0], nil
	default:
		return protocol.SkillProposal{}, errors.New("several proposals have this name, use scope/name@version from /skill-proposals")
	}
}

func (s *skillScreens) confirmSkillProposalDecision(decision protocol.SkillProposal, verdict skillProposalVerdict) {
	var content strings.Builder
	content.WriteString("Revision: " + decision.Version + "\n\n")
	for _, section := range skillProposalsDocument([]protocol.SkillProposal{decision}).Sections {
		content.WriteString(section.Title + "\n" + section.Text + "\n\n")
	}
	s.confirm(verdict.title()+" this Skill proposal?", verdict.confirmation(), strings.TrimSpace(content.String()), func() {
		s.decideSkillProposal(decision, verdict)
	})
}

func (s *skillScreens) decideSkillProposal(proposal protocol.SkillProposal, verdict skillProposalVerdict) {
	text := verdict.wording(proposal.Name)
	started := s.tasks.announcing(s, text.doing).admissionMutation(skillOperation,
		func(ctx context.Context) (protocol.Publication, error) {
			return s.service.ReviewSkill(ctx, proposal, protocol.SkillDecision(verdict))
		},
		func(result protocol.Publication, err error) {
			if err != nil {
				warnFailed(s, text.do, err)
				return
			}
			switch {
			case result.Problem != nil:
				s.Warn(text.done + ", but could not publish it: " + failure.Explain(result.Problem))
			case result.Decision == protocol.PublicationApproved && result.State != protocol.PublicationPublished:
				s.Tell(text.done + ", its publication is " + string(result.State))
			default:
				s.Tell(text.done)
			}
		},
	)
	if !started {
		s.Warn(skillOperation.busy().Error())
	}
}
