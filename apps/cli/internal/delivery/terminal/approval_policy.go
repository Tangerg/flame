package terminal

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
)

type approvalModes struct {
	defaults protocol.Policy
	session  protocol.EffectiveMode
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
	return approvalModes{defaults: defaults, session: effective}, nil
}

func (m approvalModes) selected() string {
	if m.session.PlanOnly {
		return "plan"
	}
	return string(m.session.Base)
}

func (m approvalModes) label() string {
	if m.session.Version == "" {
		return "Approval mode"
	}
	return approvalModeTitle(m.selected())
}

type approvalModeChoice struct {
	mode   string
	detail string
}

type approvalScreens struct {
	screenHost
	service ApprovalPolicy
	busy    func() bool
	current approvalModes
	modes   *pickerDialog[approvalModeChoice]
	rules   *pickerDialog[protocol.Rule]
}

func newApprovalScreens(host screenHost, service ApprovalPolicy, busy func() bool) *approvalScreens {
	p := &approvalScreens{screenHost: host, service: service, busy: busy}
	p.modes = newPickerDialog(pickerDialogConfig[approvalModeChoice]{
		stack: host.stack, title: "Approval mode", verb: always[approvalModeChoice]("change"),
		pickerConfig: pickerConfig[approvalModeChoice]{
			placeholder: "search approval modes", column: approvalModeColumn,
			label:  func(choice approvalModeChoice) string { return approvalModeTitle(choice.mode) },
			detail: func(choice approvalModeChoice) string { return choice.detail },
			key:    func(choice approvalModeChoice) string { return choice.mode },
			indicator: func(choice approvalModeChoice) text.Line {
				return chosenMark(host.theme, choice.mode == p.current.selected())
			},
			empty: func() string {
				if len(p.current.defaults.Allowed) == 0 {
					return "Reading approval modes" + host.theme.Glyphs.Ellipsis
				}
				return ""
			},
			choose: func(choice approvalModeChoice) {
				if choice.mode == "plan" {
					p.confirmPlanMode(!p.current.session.PlanOnly)
					return
				}
				p.confirmMode(choice)
			},
		},
	})
	p.rules = newPickerDialog(pickerDialogConfig[protocol.Rule]{
		stack: host.stack, title: "Remembered rules", verb: always[protocol.Rule]("forget"),
		pickerConfig: pickerConfig[protocol.Rule]{
			placeholder: "search rules",
			label: func(rule protocol.Rule) string {
				return ruleTool(rule.Tool) + "  " + ruleTarget(rule.Subject)
			},
			detail: ruleEffect,
			choose: p.confirmForget,
		},
	})
	return p
}

const approvalModeColumn = 14

func (p *approvalScreens) changeSession() {
	p.current = approvalModes{}
	p.refresh()
}

func (p *approvalScreens) refresh() {
	sessionID := p.session.current.ID
	p.tasks.application(approvalModeReadOperation,
		retry.UntilReached(func(ctx context.Context) (approvalModes, error) { return readApprovalModes(ctx, p.service, sessionID) }),
		func(result approvalModes, err error) {
			previous := p.current
			p.current = result
			if err != nil {
				p.modes.dialog.Dismiss()
				p.message("could not read approval modes: " + err.Error())
				return
			}
			if p.modes.dialog.Open() {
				p.modes.picker.List().SetItems(p.choices())
				if previous.session.Version == "" {
					p.selectCurrentMode()
				}
			}
		})
}

func (p *approvalScreens) choices() []approvalModeChoice {
	items := make([]approvalModeChoice, 0, len(p.current.defaults.Allowed)+1)
	for _, mode := range p.current.defaults.Allowed {
		items = append(items, approvalModeChoice{mode: string(mode), detail: approvalModeDetail(mode)})
	}
	if p.current.session.Version != "" && p.service.SupportsFeature(protocol.FeaturePlan) {
		detail := "Investigate without making changes, in this session only"
		if p.busy() {
			detail = "Finish the active run or pending review first"
		} else if p.current.session.PlanOnly {
			detail = "Leave Plan and follow the default, " + approvalModeTitle(p.current.defaults.Mode)
		}
		items = append(items, approvalModeChoice{mode: "plan", detail: detail})
	}
	return items
}

func approvalModeDetail(mode protocol.ApprovalMode) string {
	switch mode {
	case protocol.ApprovalModeSafe:
		return "Ask before anything except reading"
	case protocol.ApprovalModeBalanced:
		return "Allow edits and network access"
	case protocol.ApprovalModeAuto:
		return "Let AI review eligible edits and commands"
	case protocol.ApprovalModeYolo:
		return "Run routine actions without asking"
	}
	return ""
}

func (p *approvalScreens) selectCurrentMode() {
	current := func(choice approvalModeChoice) bool { return choice.mode == p.current.selected() }
	if index := slices.IndexFunc(p.choices(), current); index >= 0 {
		p.modes.picker.List().Select(index)
	}
}

func (p *approvalScreens) ChooseApprovalMode(name string) error {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		p.modes.show(p.choices())
		p.selectCurrentMode()
		p.refresh()
		return nil
	}
	if p.current.session.Version == "" {
		p.refresh()
		return errors.New("approval modes unavailable, use /mode to reload")
	}
	if name == "plan" || name == "default" {
		if !p.service.SupportsFeature(protocol.FeaturePlan) {
			return errors.New("plan mode is unavailable")
		}
		p.confirmPlanMode(name != "default")
		return nil
	}
	for _, choice := range p.choices() {
		if choice.mode == name {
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
		p.message(target + " is already the default approval mode")
		return
	}
	detail := "This affects future tool checks in all sessions and clients. Pending approvals still need an answer."
	if mode == protocol.ApprovalModeAuto {
		detail += "\n\nThe utility model sees eligible tool arguments. Uncertain or failed reviews ask you."
	}
	if p.current.session.PlanOnly {
		detail += "\n\nThis session stays in read-only Plan."
	}
	request := protocol.SetApprovalModeRequest{Version: p.current.defaults.Version, Mode: mode}
	p.confirm("Make "+target+" the default approval mode?", "Set default to "+target, detail, func() { p.setApprovalMode(request) })
}

func (p *approvalScreens) confirmPlanMode(enabled bool) {
	if p.busy() {
		p.message("finish the active run or pending review before switching Plan mode")
		return
	}
	if enabled == p.current.session.PlanOnly {
		p.message("Session is already in " + p.current.label())
		return
	}
	action := "Enter Plan"
	detail := "Read-only investigation. Writes, commands and network access are blocked. Use /mode default to leave."
	if !enabled {
		action = "Leave Plan"
		detail = "It follows the default approval mode again, " + approvalModeTitle(p.current.defaults.Mode) + ". This starts no work and leaves the saved plan unchanged."
	}
	request := protocol.SetPlanModeRequest{SessionID: p.session.current.ID, Version: p.current.session.Version, Enabled: enabled}
	p.confirm(action+" for this session only?", action, detail, func() {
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
		func(ctx context.Context) (protocol.EffectiveMode, error) {
			return p.service.SetPlanMode(ctx, request)
		},
		func(_ protocol.EffectiveMode, err error) {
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
	request := protocol.SetPlanModeRequest{SessionID: a.lifecycle.state.current.ID, Version: a.screens.approvals.current.session.Version, Enabled: true}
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

func (p *approvalScreens) setApprovalMode(request protocol.SetApprovalModeRequest) {
	if !p.tasks.admissionMutation(approvalModeOperation,
		func(ctx context.Context) (protocol.Policy, error) {
			return p.service.SetApprovalMode(ctx, request)
		},
		func(applied protocol.Policy, err error) {
			p.refresh()
			if err != nil {
				p.message("could not set approval mode: " + err.Error())
				return
			}
			p.message(approvalModeTitle(applied.Mode) + " is now the default approval mode")
		}) {
		p.message(approvalModeOperation.busy().Error())
	}
}

// ruleTarget names what a rule matches. Only a digest remains of the exact
// arguments a rule was made for.
func ruleTarget(subject protocol.MatchSubject) string {
	switch {
	case subject.Kind == protocol.ApprovalSubjectAll:
		return "every call"
	case subject.Field == protocol.MatchTools:
		return strings.Join(subject.Names, ", ")
	case subject.Field == protocol.MatchArguments:
		return "one exact set of arguments"
	}
	return subject.Value
}

func ruleTool(tool protocol.ToolID) string {
	if tool.ServerID != "" {
		return tool.ServerID + "/" + tool.Name
	}
	return tool.Name
}

func ruleEffect(rule protocol.Rule) string {
	scope := "this " + string(rule.Scope)
	if rule.Scope == protocol.ApprovalRuleScopeGlobal {
		scope = "everywhere"
	}
	effect := string(rule.Decision) + format.Separator + scope
	if rule.Stale {
		effect += format.Separator + "no longer applies"
	}
	return effect
}

func (p *approvalScreens) ShowRules(identity string) error {
	identity = strings.TrimSpace(identity)
	sessionID := p.session.current.ID
	p.status.notify("loading approval rules")
	if !p.tasks.session(approvalRuleOperation,
		func(ctx context.Context) ([]protocol.Rule, error) {
			set, err := p.service.ListRules(ctx, sessionID)
			return set.Data, err
		},
		func(rules []protocol.Rule, err error) {
			switch {
			case err != nil:
				p.message("load approval rules failed: " + err.Error())
			case identity != "":
				rule, err := resolveApprovalRule(rules, identity)
				if err != nil {
					p.message(err.Error())
					return
				}
				p.confirmForget(rule)
			case len(rules) == 0:
				p.message("No remembered approval rules.")
			default:
				p.rules.show(rules)
			}
		}) {
		return approvalRuleOperation.busy()
	}
	return nil
}

func (p *approvalScreens) confirmForget(rule protocol.Rule) {
	effect, subject := rememberedRule(rule.RuleSpec, "")
	var stale string
	if rule.Stale {
		stale = "It no longer applies. The tool changed or the rule expired."
	}
	content := strings.Join(nonEmptyStrings([]string{effect, subject, stale}), "\n\n")
	p.confirm("Forget this rule?", "Forget", content, func() {
		p.deleteApprovalRule(protocol.RemoveRuleRequest{RuleID: rule.ID, Version: rule.Version})
	})
}

func (p *approvalScreens) deleteApprovalRule(request protocol.RemoveRuleRequest) {
	sessionID := p.session.current.ID
	p.status.notify("forgetting approval rule")
	if !p.tasks.admissionMutation(approvalRuleOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, p.service.RemoveRule(ctx, request)
		},
		func(_ struct{}, err error) {
			if err != nil {
				p.message("forget approval rule failed: " + err.Error())
				return
			}
			if p.session.current.ID != sessionID {
				return
			}
			// Runtime also acknowledges a rule that changed meanwhile and stayed.
			if err := p.ShowRules(""); err != nil {
				p.message(err.Error())
			}
		}) {
		p.message(approvalRuleOperation.busy().Error())
	}
}

func (p *approvalScreens) setApprovalRule(request protocol.PutRuleRequest) error {
	source := conversation.RuleToolLabel(request.Spec.Tool)
	action := "global " + string(request.Spec.Decision)
	p.confirm("Apply "+action+" to all calls to this tool?", "Remember "+action, source, func() {
		label := "remembering " + action + " for " + source
		p.status.notify(label)
		if !p.tasks.admissionMutation(approvalRuleOperation,
			func(ctx context.Context) (struct{}, error) {
				return struct{}{}, p.service.PutRule(ctx, request)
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
