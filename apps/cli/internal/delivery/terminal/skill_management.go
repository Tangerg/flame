package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const instructionsSectionTitle = "Instructions"

type skillScreens struct {
	screenHost
	service Skills
}

func (s *skillScreens) ShowDiscoveredSkills(name string) {
	if name = strings.TrimSpace(name); name != "" {
		s.reader.show(s.skillDetailReaderQuery(name))
		return
	}
	s.reader.show(s.discoveredSkillsReaderQuery())
}

func (s *skillScreens) skillDetailReaderQuery(name string) *readerQuery {
	bound := s.session.current.Workspace
	return &readerQuery{status: "loading skill detail", follows: followsTopic(protocol.TopicSkills), read: func(ctx context.Context) (readerDocument, error) {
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
	bound := s.session.current.Workspace
	return &readerQuery{
		status:  "loading discovered skills",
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
	bound := s.session.current.Workspace
	return &readerQuery{
		status:  "loading skill proposals",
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
	return s.changeSkillLifecycle("archiving skill", name, protocol.SkillArchived)
}

func (s *skillScreens) RestoreSkill(name string) error {
	return s.changeSkillLifecycle("restoring skill", name, protocol.SkillActive)
}

func (s *skillScreens) changeSkillLifecycle(
	status, name string,
	state protocol.SkillState,
) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("a skill name is required")
	}
	s.status.notify(status + " " + name)
	started := s.tasks.admissionMutation(skillOperation,
		func(ctx context.Context) (string, error) {
			return name, s.service.SetSkillState(ctx, name, state)
		},
		func(changed string, err error) {
			if err != nil {
				s.message(status + " failed: " + err.Error())
				return
			}
			s.message(status + " complete · " + changed)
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

func (v skillProposalVerdict) progress() string {
	if v == approveSkillProposal {
		return "approving"
	}
	return "rejecting"
}

func (s *skillScreens) PrepareSkillProposalDecision(identity string, verdict skillProposalVerdict) error {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return errors.New("a proposal name, scope/name or scope/name@version is required")
	}
	bound := s.session.current.Workspace
	s.status.notify("loading skill proposal " + identity)
	started := s.tasks.session(skillOperation,
		func(ctx context.Context) (protocol.SkillProposal, error) {
			proposals, err := s.service.Proposals(ctx, bound.ID)
			if err != nil {
				return protocol.SkillProposal{}, err
			}
			return resolveSkillProposal(proposals, identity)
		},
		func(decision protocol.SkillProposal, err error) {
			if err != nil {
				s.message("load skill proposal failed: " + err.Error())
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
		return protocol.SkillProposal{}, errors.New("skill proposal not found: " + identity)
	case 1:
		return matches[0], nil
	default:
		return protocol.SkillProposal{}, errors.New("skill proposal name is ambiguous; use scope/name@version from /skill-proposals")
	}
}

func (s *skillScreens) confirmSkillProposalDecision(decision protocol.SkillProposal, verdict skillProposalVerdict) {
	var content strings.Builder
	content.WriteString("Revision: " + decision.Version + "\n\n")
	for _, section := range skillProposalsDocument([]protocol.SkillProposal{decision}).Sections {
		content.WriteString(section.Title + "\n" + section.Text + "\n\n")
	}
	question := "Decide this exact revision · PgUp/PgDn scroll"
	s.confirm(verdict.title()+" Skill proposal", question, verdict.confirmation(), content.String(), func() {
		s.decideSkillProposal(decision, verdict)
	})
}

func (s *skillScreens) decideSkillProposal(proposal protocol.SkillProposal, verdict skillProposalVerdict) {
	verb := verdict.progress()
	s.status.notify(verb + " skill proposal " + proposal.Name)
	started := s.tasks.admissionMutation(skillOperation,
		func(ctx context.Context) (protocol.Publication, error) {
			return s.service.ReviewSkill(ctx, proposal, protocol.SkillDecision(verdict))
		},
		func(result protocol.Publication, err error) {
			if err != nil {
				s.message(verb + " skill proposal failed: " + err.Error())
				return
			}
			message := string(result.Decision) + " · " + string(proposal.Scope) + "/" + proposal.Name
			if result.Decision == protocol.PublicationApproved {
				message += " · publication " + string(result.State)
			}
			if result.Problem != nil {
				message += " · " + result.Problem.Message
			}
			s.message(message)
		},
	)
	if !started {
		s.message(skillOperation.busy().Error())
	}
}
