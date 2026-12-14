package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/layout"
)

type approvalModes struct {
	defaults protocol.ApprovalModeResult
	session  protocol.SessionApprovalMode
}

func readApprovalModes(ctx context.Context, service ApprovalPolicy, sessionID string) (approvalModes, error) {
	defaults, err := service.GetApprovalMode(ctx)
	if err != nil {
		return approvalModes{}, err
	}
	effective, err := service.GetSessionApprovalMode(ctx, sessionID)
	if err != nil {
		return approvalModes{}, err
	}
	return approvalModes{defaults: defaults, session: effective.Mode}, nil
}

func (m approvalModes) label() string {
	if m.session == "" {
		return "Approval mode"
	}
	label := approvalModeTitle(m.session)
	if m.session == protocol.SessionApprovalModePlan {
		label += " · default " + approvalModeTitle(m.defaults.Mode)
	}
	return label
}

type approvalModeChoice struct {
	mode   protocol.SessionApprovalMode
	detail string
}

type approvalScreens struct {
	screenHost
	service ApprovalPolicy
	busy    func() bool
	current approvalModes
	modes   *pickerDialog[approvalModeChoice]
	rules   *pickerDialog[protocol.ApprovalRule]
}

func newApprovalScreens(host screenHost, service ApprovalPolicy, busy func() bool) *approvalScreens {
	p := &approvalScreens{screenHost: host, service: service, busy: busy}
	p.modes = newPickerDialog(pickerDialogConfig[approvalModeChoice]{
		stack: host.stack, theme: host.theme, glyphs: host.glyphs, title: "Runtime approval mode", search: "search approval modes",
		where: layout.Placement{Width: wideDialogWidth, Height: 11},
		label: func(choice approvalModeChoice) string {
			label := approvalModeTitle(choice.mode)
			if choice.mode == protocol.SessionApprovalModePlan {
				return label + " · this session"
			}
			if choice.mode == protocol.SessionApprovalMode(p.current.defaults.Mode) {
				label += " · default"
			}
			return label
		},
		detail: func(choice approvalModeChoice) string { return choice.detail },
		same:   func(a, b approvalModeChoice) bool { return a.mode == b.mode },
		choose: func(choice approvalModeChoice) {
			if choice.mode == protocol.SessionApprovalModePlan {
				p.confirmPlanMode(p.current.session != protocol.SessionApprovalModePlan)
				return
			}
			p.confirmMode(choice)
		},
	})
	p.modes.picker.hint = "· enter review · esc close"
	p.rules = newPickerDialog(pickerDialogConfig[protocol.ApprovalRule]{
		stack: host.stack, theme: host.theme, glyphs: host.glyphs, title: "Forget approval rule", search: "search by tool, subject, scope or ID",
		where: layout.Placement{Width: wideDialogWidth, Height: runtimeOptionsDialogHeight},
		label: func(rule protocol.ApprovalRule) string {
			return rule.ModelName + " · " + conversation.ApprovalSubject(rule.Subject)
		},
		detail: func(rule protocol.ApprovalRule) string { return ruleSummary(rule) + " · " + rule.ID },
		choose: p.confirmForget,
	})
	return p
}

func (p *approvalScreens) changeSession() {
	p.current = approvalModes{}
	p.refresh()
}

func (p *approvalScreens) refresh() {
	sessionID := p.session.current.ID
	p.tasks.application(approvalModeReadOperation,
		func(ctx context.Context) (approvalModes, error) { return readApprovalModes(ctx, p.service, sessionID) },
		func(result approvalModes, err error) {
			initial := p.current.session == ""
			p.current = result
			if err != nil {
				p.modes.dialog.Dismiss()
				p.message("could not read approval modes: " + err.Error())
				return
			}
			if p.modes.dialog.Open() {
				items := p.choices()
				p.modes.picker.SetItems(items)
				p.presentModes(items, initial)
			}
		})
}

func (p *approvalScreens) choices() []approvalModeChoice {
	items := make([]approvalModeChoice, 0, len(p.current.defaults.Modes)+1)
	for _, policy := range p.current.defaults.Modes {
		items = append(items, approvalModeChoice{mode: protocol.SessionApprovalMode(policy.Mode), detail: approvalPolicyDetail(policy)})
	}
	if p.current.session != "" && p.service.SupportsFeature(protocol.FeaturePlan) {
		detail := "Enter read-only Plan · investigate before making changes"
		if p.busy() {
			detail = "Finish the active run or pending review first"
		} else if p.current.session == protocol.SessionApprovalModePlan {
			detail = "Leave Plan · follow the Runtime default"
		}
		items = append(items, approvalModeChoice{mode: protocol.SessionApprovalModePlan, detail: detail})
	}
	return items
}

func (p *approvalScreens) presentModes(items []approvalModeChoice, selectCurrent bool) {
	p.modes.dialog.SetTitle("Runtime approval mode · session " + p.current.label())
	if selectCurrent {
		for i, choice := range items {
			if choice.mode == p.current.session {
				p.modes.picker.Filter().Select(i)
				break
			}
		}
	}
}

func (p *approvalScreens) ChooseApprovalMode(name string) error {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		items := p.choices()
		p.modes.show(items)
		p.presentModes(items, true)
		p.refresh()
		return nil
	}
	if p.current.session == "" {
		p.refresh()
		return errors.New("approval modes unavailable, use /mode to reload")
	}
	if name == string(protocol.SessionApprovalModePlan) || name == "default" {
		if !p.service.SupportsFeature(protocol.FeaturePlan) {
			return errors.New("plan mode is unavailable")
		}
		p.confirmPlanMode(name != "default")
		return nil
	}
	for _, choice := range p.choices() {
		if string(choice.mode) == name {
			p.confirmMode(choice)
			return nil
		}
	}
	return errors.New("unknown approval mode, use /mode to see available modes")
}

func (p *approvalScreens) toggleApprovalMode(target protocol.ApprovalMode) error {
	if p.current.defaults.Mode == target {
		target = protocol.ApprovalModeSafe
	}
	return p.ChooseApprovalMode(string(target))
}

func (p *approvalScreens) confirmMode(choice approvalModeChoice) {
	mode := protocol.ApprovalMode(choice.mode)
	target := approvalModeTitle(mode)
	if mode == p.current.defaults.Mode {
		p.message("Runtime default is already " + target)
		return
	}
	question := "Set " + target + " as the Runtime default for all clients?"
	detail := target + " · " + choice.detail
	if mode == protocol.ApprovalModeAuto {
		detail += "\nThe utility model sees eligible tool arguments. Uncertain or failed reviews ask you."
	}
	detail += "\n\nThis affects future tool checks across sessions. Pending approvals still need an answer."
	if p.current.session == protocol.SessionApprovalModePlan {
		detail += "\nThis session stays in read-only Plan."
	}
	p.confirm("Change Runtime approval mode", question, "Set default to "+target, detail, func() { p.setApprovalMode(mode) })
}

func (p *approvalScreens) confirmPlanMode(enabled bool) {
	if p.busy() {
		p.message("finish the active run or pending review before switching Plan mode")
		return
	}
	if enabled == (p.current.session == protocol.SessionApprovalModePlan) {
		p.message("Session is already in " + p.current.label())
		return
	}
	action := "Enter Plan"
	detail := "Read-only investigation. Writes, commands and network access are blocked. Use /mode default to leave."
	if !enabled {
		action = "Leave Plan"
		detail = "Use the Runtime default (currently " + approvalModeTitle(p.current.defaults.Mode) + "). This starts no work and leaves the saved plan unchanged."
	}
	request := protocol.SetPlanModeRequest{SessionID: p.session.current.ID, Enabled: enabled}
	p.confirm("Session Plan mode", action+" for this session only?", action, detail, func() {
		if err := p.setPlanMode(request, nil); err != nil {
			p.message(err.Error())
		}
	})
}

func (p *approvalScreens) setPlanMode(request protocol.SetPlanModeRequest, after func()) error {
	if p.session.current.ID != request.SessionID {
		return errors.New("session changed, reopen the approval modes")
	}
	if !p.tasks.sessionSettlement(approvalModeOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, p.service.SetPlanMode(ctx, request)
		},
		func(_ struct{}, err error) {
			p.refresh()
			if err != nil {
				p.message("could not change Plan mode: " + err.Error())
				return
			}
			if after != nil {
				after()
			}
		}) {
		return approvalModeOperation.busy()
	}
	return nil
}

func (a *app) enterPlan(description string) error {
	if a.runs.blocksAdmission() {
		return errors.New("finish the active run before entering Plan")
	}
	draft, err := a.composer.message()
	if err != nil {
		return err
	}
	description = strings.TrimSpace(description)
	request := protocol.SetPlanModeRequest{SessionID: a.lifecycle.state.current.ID, Enabled: true}
	return a.screens.approvals.setPlanMode(request, func() {
		current, err := a.composer.message()
		if err != nil || !current.Equal(draft) {
			a.message("entered Plan, kept the edited draft unsent")
			return
		}
		if description == "" {
			a.composer.replaceDraft(draft.WithText(""))
			return
		}
		a.dispatchPrompt(draft.WithText(description))
	})
}

func (p *approvalScreens) setApprovalMode(mode protocol.ApprovalMode) {
	if !p.tasks.admissionMutation(approvalModeOperation,
		func(ctx context.Context) (protocol.ApprovalModeResult, error) {
			return p.service.SetApprovalMode(ctx, mode)
		},
		func(applied protocol.ApprovalModeResult, err error) {
			p.refresh()
			if err != nil {
				p.message("could not set approval mode: " + err.Error())
				return
			}
			p.message("Runtime default · " + approvalModeTitle(applied.Mode))
		}) {
		p.message(approvalModeOperation.busy().Error())
	}
}

func (p *approvalScreens) ShowApprovalRules() {
	p.reader.show(p.approvalRulesReaderQuery())
}

func (p *approvalScreens) approvalRulesReaderQuery() *readerQuery {
	sessionID := p.session.current.ID
	return &readerQuery{
		status: "loading approval rules", follows: followsTopic(protocol.TopicApprovalsChanged, protocol.TopicMCPChanged),
		read: func(ctx context.Context) (readerDocument, error) {
			rules, err := p.service.ListApprovalRules(ctx, sessionID)
			if err != nil {
				return readerDocument{}, err
			}
			return approvalRulesDocument(rules)
		},
	}
}

func ruleSummary(rule protocol.ApprovalRule) string {
	label := string(rule.Decision) + " · " + string(rule.Scope)
	if rule.Stale {
		label += " · stale"
	}
	return label
}

func (p *approvalScreens) PrepareDeleteApprovalRule(identity string) error {
	identity = strings.TrimSpace(identity)
	sessionID := p.session.current.ID
	p.status.note("loading approval rules")
	if !p.tasks.session(approvalRuleOperation,
		func(ctx context.Context) ([]protocol.ApprovalRule, error) {
			return p.service.ListApprovalRules(ctx, sessionID)
		},
		func(rules []protocol.ApprovalRule, err error) {
			if err != nil {
				p.message("load approval rules failed: " + err.Error())
				return
			}
			if identity == "" {
				if len(rules) == 0 {
					p.message(noApprovalRules)
					return
				}
				p.rules.show(rules)
				return
			}
			rule, err := resolveApprovalRule(rules, identity)
			if err != nil {
				p.message(err.Error())
				return
			}
			p.confirmForget(rule)
		}) {
		return approvalRuleOperation.busy()
	}
	return nil
}

func (p *approvalScreens) confirmForget(rule protocol.ApprovalRule) {
	source, err := mcp.ToolLabel(rule.Tool)
	if err != nil {
		p.message(err.Error())
		return
	}
	content := rule.ModelName + " · " + source + "\n" + conversation.ApprovalSubject(rule.Subject)
	if rule.Dir != "" {
		content += "\n" + rule.Dir
	}
	content += "\n\nRule ID · " + rule.ID
	p.confirm("Forget approval rule", "Forget this rule · "+ruleSummary(rule)+"?", "Forget permanently", content, func() {
		p.deleteApprovalRule(protocol.ForgetApprovalRuleRequest{ID: rule.ID, ExpectedDecision: &rule.Decision})
	})
}

func (p *approvalScreens) deleteApprovalRule(request protocol.ForgetApprovalRuleRequest) {
	sessionID := p.session.current.ID
	p.status.note("forgetting approval rule " + request.ID)
	if !p.tasks.admissionMutation(approvalRuleOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, p.service.ForgetApprovalRule(ctx, request)
		},
		func(_ struct{}, err error) {
			if err != nil {
				p.message("forget approval rule failed: " + err.Error())
				return
			}
			p.status.note("forget request processed · " + request.ID)
			if p.session.current.ID == sessionID {
				p.ShowApprovalRules()
			}
		}) {
		p.message(approvalRuleOperation.busy().Error())
	}
}

func (p *approvalScreens) setApprovalRule(request protocol.SetApprovalRuleRequest) error {
	source, err := mcp.ToolLabel(request.Tool)
	if err != nil {
		return err
	}
	action := "global " + string(request.Decision)
	p.confirm("Remember MCP permission", "Apply "+action+" to all calls to this tool?", "Remember "+action, source, func() {
		label := "remembering " + action + " for " + source
		p.status.note(label)
		if !p.tasks.admissionMutation(approvalRuleOperation,
			func(ctx context.Context) (struct{}, error) {
				return struct{}{}, p.service.SetApprovalRule(ctx, request)
			},
			func(_ struct{}, err error) {
				if err != nil {
					p.message(label + " failed: " + err.Error())
					return
				}
				p.message(label + " accepted")
			},
		) {
			p.message(approvalRuleOperation.busy().Error())
		}
	})
	return nil
}
