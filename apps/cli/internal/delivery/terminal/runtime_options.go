package terminal

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const noneLabel = "none"

const runtimeOptionsDialogHeight = 14

type runOptionScreens struct {
	screenHost
	service   Runtime
	options   *authoring.RunOptions
	lifecycle *sessionLifecycle
	models    *pickerDialog[protocol.Model]

	observing      func() bool
	displayOptions func() authoring.RunOptions
	presentOptions func()
}

func (o *runOptionScreens) buildModelPicker(theme kit.Theme, glyphs kit.Glyphs) {
	o.models = newPickerDialog(pickerDialogConfig[protocol.Model]{
		stack: o.stack, theme: theme, glyphs: glyphs, title: modelsTitle, search: "search models",
		where: layout.Placement{Width: wideDialogWidth, Height: standardDialogHeight},
		label: func(model protocol.Model) string {
			label := model.DisplayName
			if label == "" {
				label = model.ID
			}
			if model.Deprecated {
				label += " · deprecated"
			}
			return label
		},
		detail: func(model protocol.Model) string { return model.Provider + "/" + model.ID },
		same:   func(a, b protocol.Model) bool { return a.Provider == b.Provider && a.ID == b.ID },
		preview: func(model protocol.Model, _ int) []text.Line {
			lines := []text.Line{text.Of(model.Provider+"/"+model.ID, theme.Strong)}
			for _, line := range modelCatalogLines(model) {
				lines = append(lines, text.Of(line, theme.Muted))
			}
			return lines
		},
		choose:    o.selectSessionModel,
		dismissed: func() { o.tasks.operations.Cancel(pickerCatalogOperation) },
	})
	o.models.picker.indicator = func(model protocol.Model) text.Line {
		if o.isCurrentModel(model) {
			return text.Of(glyphs.Taken+" ", theme.Success)
		}
		return text.Of("  ", theme.Subtle)
	}
	o.models.picker.empty = func() string {
		if o.tasks.operations.Active(pickerCatalogOperation) {
			return "Loading models" + glyphs.Ellipsis
		}
		return "No models available · esc close"
	}
}

func (a *app) refreshDefaultModel() {
	a.tasks.application(defaultModelOperation, a.runtime.ListModels, func(models []protocol.Model, err error) {
		a.runtimeModel = conversation.ModelRef{}
		for _, model := range models {
			if model.Default {
				a.runtimeModel = conversation.ModelRef{Provider: model.Provider, Model: model.ID}
				break
			}
		}
		a.presentOptions()
		if err != nil {
			a.message("load default model: " + statusLineText(err.Error()))
		}
	})
}

func (o *runOptionScreens) isCurrentModel(model protocol.Model) bool {
	options := o.displayOptions()
	return model.Provider == options.Provider && model.ID == options.Model
}

func (o *runOptionScreens) selectSessionModel(model protocol.Model) {
	target := o.lifecycle.state.current
	o.lifecycle.runSessionChange("selecting model", editSession,
		func(ctx context.Context) (conversation.Session, error) {
			return o.service.SetSessionDefaults(ctx, protocol.SetSessionDefaultsRequest{
				SessionID: target.ID, Version: target.DefaultsVersion,
				Model: protocol.Set(protocol.SessionModel{Provider: model.Provider, Model: model.ID}),
			})
		},
		func(updated conversation.Session) error {
			// The Session now owns the choice. A retained launch override would
			// outrank it here and follow the user into every other Session.
			o.options.Provider, o.options.Model, o.options.ReasoningEffort = "", "", ""
			o.lifecycle.setActiveSession(updated)
			o.syncOptions("model · " + updated.Provider + "/" + updated.Model)
			return nil
		},
	)
}

func (o *runOptionScreens) ChooseModel() {
	if o.observing() {
		o.message("model changes apply between runs")
		return
	}
	o.models.show(nil)
	o.refreshModelPicker()
}

func (o *runOptionScreens) refreshModelPicker() {
	presentation := o.models.dialog.Presentation()
	if !presentation.Valid() {
		return
	}
	o.tasks.session(pickerCatalogOperation,
		func(ctx context.Context) ([]protocol.Model, error) { return o.service.ListModels(ctx) },
		func(models []protocol.Model, err error) {
			if !presentation.Valid() {
				return
			}
			if err != nil && len(models) == 0 {
				if o.models.picker.Filter().Len() == 0 {
					o.models.dialog.Dismiss()
				}
				o.message("could not load models: " + err.Error())
				return
			}
			picker := o.models.picker
			initial := picker.Filter().Len() == 0 && picker.Query().Empty()
			picker.SetItems(models)
			if initial {
				if index := slices.IndexFunc(models, o.isCurrentModel); index >= 0 {
					picker.Filter().Select(index)
				}
			}
			o.status.note("choose a provider-qualified model")
			if err != nil {
				o.message("model catalog incomplete: " + err.Error())
			}
		},
	)
}

func (o *runOptionScreens) ShowRuntimeStatus(outcome conversation.Outcome) {
	sessionID := o.session.current.ID
	o.tasks.session(pickerCatalogOperation,
		func(ctx context.Context) (approvalModes, error) { return readApprovalModes(ctx, o.service, sessionID) },
		func(result approvalModes, err error) {
			document := readerDocument{Title: "Runtime status"}
			if outcome.Status == runoutcome.Failed || outcome.Status == runoutcome.Lost {
				document.Sections = append(document.Sections, toolSection{
					Title: "Last run · " + string(outcome.Status), Style: toolSectionParagraph, Text: outcome.Explanation(),
				})
			}
			if err != nil {
				document.Sections = append(document.Sections, toolSection{
					Title: "Runtime status unavailable", Style: toolSectionParagraph, Text: err.Error(),
				})
			} else {
				document.Sections = append(document.Sections, runtimeStatusSections(o.service, o.displayOptions(), result)...)
			}
			o.reader.open(nil, document)
		},
	)
}

func runtimeStatusSections(profile RuntimeProfile, options authoring.RunOptions, modes approvalModes) []toolSection {
	lines := []string{
		"model: " + modelLabel(options),
		"session approval mode: " + modes.selected(),
		"Runtime default: " + string(modes.defaults.Mode),
	}
	lines = append(lines, "default policy: "+approvalPolicyDetail(modes.defaults.Gates))
	features := profile.AvailableFeatureNames()
	if len(features) == 0 {
		features = []string{noneLabel}
	}
	discovery := profile.Discovery()
	capabilities := discovery.ServerCapabilities
	limits := capabilities.Limits
	profileLines := []string{
		fmt.Sprintf("runtime: %s %s", discovery.ServerInfo.Name, discovery.ServerInfo.Version),
		"protocol: " + discovery.Revision,
		"default workspace: " + discovery.ServerInfo.DefaultWorkspace.Path,
		"home: " + discovery.ServerInfo.Home,
		"available features: " + strings.Join(features, ", "),
		fmt.Sprintf("run concurrency: %s", runConcurrencyLabel(limits.MaxConcurrentRuns)),
		fmt.Sprintf("run replay: %d events / %s / %s", limits.RunReplay.MaxEvents, formatRuntimeBytes(limits.RunReplay.MaxBytes), limits.RunReplay.Scope),
		"command replay retention: " + (time.Duration(limits.ReceiptMs) * time.Millisecond).String(),
		"MCP authorization retention: " + formatRuntimeSeconds(limits.MCPAuthorizationAttempts.RetentionSeconds),
		fmt.Sprintf("runtime subscriptions: %d topics / %d watches", limits.RuntimeSubscription.MaxTopics, limits.RuntimeSubscription.MaxWatches),
		fmt.Sprintf("surface: %d run events / %d topics / %d streaming methods", len(capabilities.RunEvents), len(capabilities.RuntimeTopics), len(capabilities.StreamingMethods)),
	}
	return []toolSection{
		{Title: "Model and approvals", Style: toolSectionParagraph, Text: strings.Join(lines, "\n")},
		{Title: "Runtime", Style: toolSectionParagraph, Text: strings.Join(profileLines, "\n")},
	}
}

func runConcurrencyLabel(maximum *int) string {
	if maximum == nil {
		return "unbounded"
	}
	return fmt.Sprintf("at most %d runs", *maximum)
}

func formatRuntimeSeconds(value int) string {
	d := time.Duration(value) * time.Second
	if d%time.Hour == 0 {
		return fmt.Sprintf("%dh", d/time.Hour)
	}
	if d%time.Minute == 0 {
		return fmt.Sprintf("%dm", d/time.Minute)
	}
	return fmt.Sprintf("%ds", value)
}

func formatRuntimeBytes(value int) string {
	const unit = 1024
	switch {
	case value >= unit*unit && value%(unit*unit) == 0:
		return fmt.Sprintf("%d MiB", value/(unit*unit))
	case value >= unit && value%unit == 0:
		return fmt.Sprintf("%d KiB", value/unit)
	default:
		return fmt.Sprintf("%d B", value)
	}
}

const noApprovalRules = "No remembered approval rules."

func approvalRulesDocument(rules []protocol.Rule) (readerDocument, error) {
	if len(rules) == 0 {
		return paragraphDocument("Approval rules", "none remembered", []string{noApprovalRules}), nil
	}
	lines := make([]string, 0, len(rules))
	for _, rule := range rules {
		subject := conversation.ApprovalSubject(rule.Subject)
		source := conversation.RuleToolLabel(rule.Tool)
		lines = append(lines, fmt.Sprintf("%s  %s  %s  %s:%s  %s  stale=%t", rule.ID, rule.Scope, rule.Decision, rule.Tool.Name, subject, source, rule.Stale))
	}
	return paragraphDocument("Approval rules", fmt.Sprintf("%d remembered", len(rules)), lines), nil
}

func resolveApprovalRule(rules []protocol.Rule, identity string) (protocol.Rule, error) {
	return resolveByID(rules, identity, "approval rule", func(rule protocol.Rule) string { return rule.ID })
}

func (o *runOptionScreens) syncOptions(message string) {
	o.presentOptions()
	o.message(message)
}

func approvalModeTitle[T ~string](mode T) string {
	switch protocol.ApprovalMode(mode) {
	case "plan":
		return "Plan"
	case protocol.ApprovalModeSafe:
		return "Safe"
	case protocol.ApprovalModeBalanced:
		return "Balanced"
	case protocol.ApprovalModeAuto:
		return "Auto-review"
	case protocol.ApprovalModeYolo:
		return "YOLO"
	default:
		return string(mode)
	}
}

func approvalPolicyDetail(gates []protocol.Gate) string {
	parts := make([]string, 0, len(gates))
	for _, gate := range gates {
		parts = append(parts, string(gate.Operation)+" "+approvalGateText(gate.Verdict))
	}
	return strings.Join(parts, " · ")
}

func approvalGateText(gate protocol.GateVerdict) string {
	switch gate {
	case protocol.GateAllow:
		return "allowed"
	case protocol.GateAsk:
		return "asks first"
	case protocol.GateReview:
		return "auto-review"
	case protocol.GateDeny:
		return "refused"
	default:
		return string(gate)
	}
}
