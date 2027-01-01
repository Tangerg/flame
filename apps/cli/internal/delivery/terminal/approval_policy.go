package terminal

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Plan mode belongs to one session, so its two words stand beside the approval
// modes the protocol defines for the whole Runtime.
const (
	planMode    = "plan"
	defaultMode = "default"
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
		return planMode
	}
	return string(m.session.Base)
}

func (m approvalModes) label() string {
	if m.session.Version == "" {
		return "Approval"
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
	modes   *control.PickerDialog[approvalModeChoice]
	rules   *control.PickerDialog[protocol.Rule]
}

func newApprovalScreens(host screenHost, service ApprovalPolicy, busy func() bool) *approvalScreens {
	p := &approvalScreens{screenHost: host, service: service, busy: busy}
	p.modes = control.NewPickerDialog(control.PickerDialogConfig[approvalModeChoice]{
		Stack: host.stack, Title: "Approval mode", Verb: control.Always[approvalModeChoice]("change"),
		PickerConfig: control.PickerConfig[approvalModeChoice]{
			Placeholder: "search approval modes", Column: approvalModeColumn,
			Label:  func(choice approvalModeChoice) string { return approvalModeTitle(choice.mode) },
			Detail: func(choice approvalModeChoice) string { return choice.detail },
			Key:    func(choice approvalModeChoice) string { return choice.mode },
			Indicator: func(choice approvalModeChoice) text.Line {
				return chosenMark(host.theme, choice.mode == p.current.selected())
			},
			Empty: func() string {
				if len(p.current.defaults.Allowed) == 0 {
					return "Reading approval modes" + host.theme.Glyphs.Ellipsis
				}
				return ""
			},
			Choose: func(choice approvalModeChoice) {
				if choice.mode == planMode {
					p.confirmPlanMode(!p.current.session.PlanOnly)
					return
				}
				p.confirmMode(choice)
			},
		},
	})
	p.rules = control.NewPickerDialog(control.PickerDialogConfig[protocol.Rule]{
		Stack: host.stack, Title: "Remembered rules", Verb: control.Always[protocol.Rule]("forget"),
		PickerConfig: control.PickerConfig[protocol.Rule]{
			Placeholder: "search rules",
			Label: func(rule protocol.Rule) string {
				return conversation.ToolLabel(rule.Tool) + "  " + ruleTarget(rule.Subject)
			},
			Detail: ruleEffect,
			Choose: p.confirmForget,
		},
	})
	return p
}

const approvalModeColumn = 14

func (s *approvalScreens) changeSession() {
	s.current = approvalModes{}
	s.refresh()
}

func (s *approvalScreens) refresh() {
	sessionID := s.session.Info.ID
	s.tasks.application(approvalModeReadOperation,
		retry.UntilReached(func(ctx context.Context) (approvalModes, error) { return readApprovalModes(ctx, s.service, sessionID) }),
		func(result approvalModes, err error) {
			previous := s.current
			s.current = result
			if err != nil {
				s.modes.Dialog.Dismiss()
				warnFailed(s, "read the approval modes", err)
				return
			}
			if s.modes.Dialog.Open() {
				s.modes.Picker.List().SetItems(s.choices())
				if previous.session.Version == "" {
					s.selectCurrentMode()
				}
			}
		})
}

func (s *approvalScreens) choices() []approvalModeChoice {
	items := make([]approvalModeChoice, 0, len(s.current.defaults.Allowed)+1)
	for _, mode := range s.current.defaults.Allowed {
		items = append(items, approvalModeChoice{mode: string(mode), detail: approvalModeDetail(mode)})
	}
	if s.current.session.Version != "" && s.service.SupportsFeature(protocol.FeaturePlan) {
		detail := "Investigate without making changes, in this session only"
		if s.busy() {
			detail = "Finish the active run or pending review first"
		} else if s.current.session.PlanOnly {
			detail = "Leave Plan and follow the default, " + approvalModeTitle(s.current.defaults.Mode)
		}
		items = append(items, approvalModeChoice{mode: planMode, detail: detail})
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

func (s *approvalScreens) selectCurrentMode() {
	current := func(choice approvalModeChoice) bool { return choice.mode == s.current.selected() }
	if index := slices.IndexFunc(s.choices(), current); index >= 0 {
		s.modes.Picker.List().Select(index)
	}
}

func (s *approvalScreens) ChooseApprovalMode(name string) error {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		s.modes.Show(s.choices())
		s.selectCurrentMode()
		s.refresh()
		return nil
	}
	if s.current.session.Version == "" {
		s.refresh()
		return errors.New("approval modes unavailable, use /mode to reload")
	}
	if name == planMode || name == defaultMode {
		if !s.service.SupportsFeature(protocol.FeaturePlan) {
			return errors.New("plan mode is unavailable")
		}
		s.confirmPlanMode(name == planMode)
		return nil
	}
	for _, choice := range s.choices() {
		if choice.mode == name {
			s.confirmMode(choice)
			return nil
		}
	}
	return errors.New("unknown approval mode, use /mode to see available modes")
}

func (s *approvalScreens) toggleApprovalMode(target protocol.ApprovalMode) error {
	if s.current.defaults.Mode == target {
		target = protocol.ApprovalModeSafe
	}
	return s.ChooseApprovalMode(string(target))
}

func (s *approvalScreens) confirmMode(choice approvalModeChoice) {
	mode := protocol.ApprovalMode(choice.mode)
	target := approvalModeTitle(mode)
	if mode == s.current.defaults.Mode {
		s.Tell(target + " is already the default approval mode")
		return
	}
	detail := "This affects future tool checks in all sessions and clients. Pending approvals still need an answer."
	if mode == protocol.ApprovalModeAuto {
		detail += "\n\nThe utility model sees eligible tool arguments. Uncertain or failed reviews ask you."
	}
	if s.current.session.PlanOnly {
		detail += "\n\nThis session stays in read-only Plan."
	}
	request := protocol.SetApprovalModeRequest{Version: s.current.defaults.Version, Mode: mode}
	s.confirm("Make "+target+" the default approval mode?", "Set default to "+target, detail, func() { s.setApprovalMode(request) })
}

func (s *approvalScreens) confirmPlanMode(enabled bool) {
	if s.busy() {
		s.Warn(errRunFirst.Error())
		return
	}
	if enabled == s.current.session.PlanOnly {
		s.Tell("this session is already in " + s.current.label())
		return
	}
	action := "Enter Plan"
	detail := "Read-only investigation. Writes, commands and network access are blocked. Use /mode default to leave."
	if !enabled {
		action = "Leave Plan"
		detail = "It follows the default approval mode again, " + approvalModeTitle(s.current.defaults.Mode) + ". This starts no work and leaves the saved plan unchanged."
	}
	request := protocol.SetPlanModeRequest{SessionID: s.session.Info.ID, Version: s.current.session.Version, Enabled: enabled}
	s.confirm(action+" for this session only?", action, detail, func() {
		if err := s.setPlanMode(request, nil); err != nil {
			s.Warn(err.Error())
		}
	})
}

func (s *approvalScreens) setPlanMode(request protocol.SetPlanModeRequest, after func()) error {
	if s.session.Info.ID != request.SessionID {
		return errors.New("session changed, reopen the approval modes")
	}
	if !s.tasks.sessionSettlement(approvalModeOperation,
		func(ctx context.Context) (protocol.EffectiveMode, error) {
			return s.service.SetPlanMode(ctx, request)
		},
		func(_ protocol.EffectiveMode, err error) {
			s.refresh()
			if err != nil {
				warnFailed(s, "change Plan mode", err)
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
		return errRunFirst
	}
	draft, err := a.composer.message()
	if err != nil {
		return err
	}
	description = strings.TrimSpace(description)
	request := protocol.SetPlanModeRequest{SessionID: a.session.Info.ID, Version: a.screens.approvals.current.session.Version, Enabled: true}
	return a.screens.approvals.setPlanMode(request, func() {
		current, err := a.composer.message()
		if err != nil || !current.Equal(draft) {
			a.status.Tell("entered Plan, kept the edited draft unsent")
			return
		}
		if description == "" {
			a.composer.replaceDraft(draft.WithText(""))
			return
		}
		a.dispatchPrompt(draft.WithText(description))
	})
}

func (s *approvalScreens) setApprovalMode(request protocol.SetApprovalModeRequest) {
	if !s.tasks.admissionMutation(approvalModeOperation,
		func(ctx context.Context) (protocol.Policy, error) {
			return s.service.SetApprovalMode(ctx, request)
		},
		func(applied protocol.Policy, err error) {
			s.refresh()
			if err != nil {
				warnFailed(s, "set the approval mode", err)
				return
			}
			s.Tell(approvalModeTitle(applied.Mode) + " is now the default approval mode")
		}) {
		s.Warn(approvalModeOperation.busy().Error())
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

func (s *approvalScreens) ShowRules(identity string) error {
	identity = strings.TrimSpace(identity)
	sessionID := s.session.Info.ID
	if !s.tasks.announcing(s, "loading the approval rules").session(approvalRuleOperation,
		func(ctx context.Context) ([]protocol.Rule, error) { return s.service.ListRules(ctx, sessionID) },
		func(rules []protocol.Rule, err error) {
			switch {
			case err != nil:
				warnFailed(s, "load the approval rules", err)
			case identity != "":
				rule, err := resolveApprovalRule(rules, identity)
				if err != nil {
					s.Warn(err.Error())
					return
				}
				s.confirmForget(rule)
			case len(rules) == 0:
				s.Tell("there are no remembered approval rules")
			default:
				s.rules.Show(rules)
			}
		}) {
		return approvalRuleOperation.busy()
	}
	return nil
}

func (s *approvalScreens) confirmForget(rule protocol.Rule) {
	effect, subject := rememberedRule(rule.RuleSpec, "")
	var stale string
	if rule.Stale {
		stale = "It no longer applies. The tool changed or the rule expired."
	}
	content := strings.Join(nonEmptyStrings([]string{effect, subject, stale}), "\n\n")
	s.confirm("Forget this rule?", "Forget", content, func() {
		s.deleteApprovalRule(protocol.RuleTarget{RuleID: rule.ID, Version: rule.Version})
	})
}

func (s *approvalScreens) deleteApprovalRule(rule protocol.RuleTarget) {
	sessionID := s.session.Info.ID
	if !s.tasks.announcing(s, "forgetting the rule").admissionMutation(approvalRuleOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, s.service.RemoveRule(ctx, rule)
		},
		func(_ struct{}, err error) {
			if err != nil {
				warnFailed(s, "forget the rule", err)
				return
			}
			if s.session.Info.ID != sessionID {
				return
			}
			if err := s.ShowRules(""); err != nil {
				s.Warn(err.Error())
			}
		}) {
		s.Warn(approvalRuleOperation.busy().Error())
	}
}

func (s *approvalScreens) setApprovalRule(request protocol.PutRuleRequest) {
	source := conversation.ToolLabel(request.Spec.Tool)
	action := "global " + string(request.Spec.Decision)
	s.confirm("Apply "+action+" to all calls to this tool?", "Remember "+action, source, func() {
		rule := action + " for " + source
		if !s.tasks.announcing(s, "remembering "+rule).admissionMutation(approvalRuleOperation,
			func(ctx context.Context) (struct{}, error) {
				return struct{}{}, s.service.PutRule(ctx, request)
			},
			func(_ struct{}, err error) {
				if err != nil {
					warnFailed(s, "remember "+rule, err)
					return
				}
				s.Tell("remembered " + rule)
			},
		) {
			s.Warn(approvalRuleOperation.busy().Error())
		}
	})
}
