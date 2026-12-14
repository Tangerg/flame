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
	if m.session != protocol.SessionApprovalMode(m.defaults.Mode) {
		label += " · default " + approvalModeTitle(m.defaults.Mode)
	}
	return label
}

type approvalScreens struct {
	screenHost
	service ApprovalPolicy
	current approvalModes
	modes   *pickerDialog[protocol.ApprovalModePolicy]
	rules   *pickerDialog[protocol.ApprovalRule]
}

func newApprovalScreens(host screenHost, service ApprovalPolicy) *approvalScreens {
	p := &approvalScreens{screenHost: host, service: service}
	p.modes = newPickerDialog(pickerDialogConfig[protocol.ApprovalModePolicy]{
		stack: host.stack, theme: host.theme, glyphs: host.glyphs, title: "Runtime approval mode", search: "search approval modes",
		where: layout.Placement{Width: standardDialogWidth, Height: 9},
		label: func(policy protocol.ApprovalModePolicy) string {
			label := approvalModeTitle(policy.Mode)
			if policy.Mode == p.current.defaults.Mode {
				label += " · default"
			}
			return label
		},
		detail: approvalPolicyDetail,
		same:   func(a, b protocol.ApprovalModePolicy) bool { return a.Mode == b.Mode },
		choose: p.confirmMode,
	})
	p.modes.picker.hint = "· all clients · enter review · esc close"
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
				p.modes.picker.SetItems(result.defaults.Modes)
				p.presentModes(initial)
			}
		})
}

func (p *approvalScreens) presentModes(selectDefault bool) {
	p.modes.dialog.SetTitle("Runtime approval mode · session " + p.current.label())
	if selectDefault {
		for i, policy := range p.current.defaults.Modes {
			if policy.Mode == p.current.defaults.Mode {
				p.modes.picker.Filter().Select(i)
				break
			}
		}
	}
}

func (p *approvalScreens) ChooseApprovalMode(name string) error {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		p.modes.show(p.current.defaults.Modes)
		p.presentModes(true)
		p.refresh()
		return nil
	}
	if name == string(protocol.SessionApprovalModePlan) {
		return errors.New("plan mode belongs to the session. Ask the agent to enter it or submit its plan for review")
	}
	for _, policy := range p.current.defaults.Modes {
		if string(policy.Mode) == name {
			p.confirmMode(policy)
			return nil
		}
	}
	if p.current.session == "" {
		p.refresh()
		return errors.New("approval modes unavailable, use /mode to reload")
	}
	return errors.New("unknown approval mode, use /mode to see available modes")
}

func (p *approvalScreens) toggleAlwaysApprove() error {
	target := protocol.ApprovalModeYolo
	if p.current.defaults.Mode == protocol.ApprovalModeYolo {
		target = protocol.ApprovalModeSafe
	}
	return p.ChooseApprovalMode(string(target))
}

func (p *approvalScreens) confirmMode(policy protocol.ApprovalModePolicy) {
	target := approvalModeTitle(policy.Mode)
	if policy.Mode == p.current.defaults.Mode {
		p.message("Runtime default is already " + target)
		return
	}
	question := "Set " + target + " as the Runtime default for all clients?"
	detail := target + " · " + approvalPolicyDetail(policy) + "\n\nThis affects future tool checks across sessions. Pending approvals still need an answer."
	if p.current.session == protocol.SessionApprovalModePlan {
		detail += "\nThis session stays in Plan until its plan is approved."
	}
	p.confirm("Change Runtime approval mode", question, "Set default to "+target, detail, func() { p.setApprovalMode(policy.Mode) })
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
