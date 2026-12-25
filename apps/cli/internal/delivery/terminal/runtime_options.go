package terminal

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type runOptionScreens struct {
	screenHost
	service   Runtime
	options   *authoring.RunOptions
	lifecycle *sessionLifecycle
	models    *pickerDialog[protocol.ModelInfo]

	observing      func() bool
	displayOptions func() authoring.RunOptions
	presentOptions func()
	offered        func() []protocol.ModelInfo
	refreshModels  func()
}

func (o *runOptionScreens) buildModelPicker() {
	theme := o.theme
	o.models = newPickerDialog(pickerDialogConfig[protocol.ModelInfo]{
		stack: o.stack, title: modelsTitle, verb: always[protocol.ModelInfo]("choose"),
		pickerConfig: pickerConfig[protocol.ModelInfo]{
			placeholder: "search models",
			label:       func(model protocol.ModelInfo) string { return cmp.Or(model.Name, model.Model) },
			detail: func(model protocol.ModelInfo) string {
				detail := model.Provider + "/" + model.Model
				if model.Deprecated {
					detail = joinStatusLabels("deprecated", detail)
				}
				return detail
			},
			key: func(model protocol.ModelInfo) string { return model.Provider + "\x00" + model.Model },
			indicator: func(model protocol.ModelInfo) text.Line {
				return chosenMark(theme, o.isCurrentModel(model))
			},
			empty: func() string {
				switch {
				case o.tasks.operations.Active(modelCatalogOperation):
					return "Loading models" + theme.Glyphs.Ellipsis
				case o.models.picker.List().Len() == 0:
					return "No models available"
				}
				return ""
			},
			preview: func(model protocol.ModelInfo, width int) kit.Stack {
				return previewLines(factLines(theme, modelFacts(model), width-previewInset(theme.Glyphs)), theme.Glyphs)
			},
			choose: o.selectSessionModel,
		},
	})
}

// chosenMark stands before the choice in force and keeps its column free
// before the others.
func chosenMark(theme kit.Theme, chosen bool) text.Line {
	if chosen {
		return text.Of(theme.Glyphs.Taken+" ", theme.Success)
	}
	return text.Of(strings.Repeat(" ", text.Width(theme.Glyphs.Taken)+1), theme.Text)
}

func (a *app) refreshModels() {
	a.tasks.application(modelCatalogOperation, retry.UntilReached(a.runtime.ListModels), func(models []protocol.ModelInfo, err error) {
		if err == nil || len(models) > 0 {
			a.models = models
		}
		a.presentOptions()
		a.screens.options.presentModels()
		if err != nil {
			a.screens.options.modelProblem("could not load models: " + statusLineText(err.Error()))
		}
	})
}

func (o *runOptionScreens) isCurrentModel(model protocol.ModelInfo) bool {
	options := o.displayOptions()
	return model.Provider == options.Provider && model.Model == options.Model
}

func (o *runOptionScreens) selectSessionModel(model protocol.ModelInfo) {
	target := o.lifecycle.state.current
	o.lifecycle.runSessionChange("selecting model", editSession,
		func(ctx context.Context) (conversation.Session, error) {
			return o.service.SetSessionDefaults(ctx, protocol.SetSessionDefaultsRequest{
				SessionID: target.ID, Version: target.DefaultsVersion,
				Model: protocol.Set(protocol.SessionModel{Provider: model.Provider, Model: model.Model}),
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
	o.models.show(o.offered())
	o.selectCurrentModel()
	o.refreshModels()
}

func (o *runOptionScreens) selectCurrentModel() {
	if index := slices.IndexFunc(o.offered(), o.isCurrentModel); index >= 0 {
		o.models.picker.List().Select(index)
	}
}

func (o *runOptionScreens) presentModels() {
	if !o.models.dialog.Open() {
		return
	}
	picker := o.models.picker
	first := picker.List().Len() == 0 && picker.Query().Empty()
	picker.List().SetItems(o.offered())
	if first {
		o.selectCurrentModel()
	}
}

func (o *runOptionScreens) modelProblem(problem string) {
	if o.models.dialog.Open() {
		o.models.dialog.warn(problem)
		return
	}
	o.message(problem)
}

func (o *runOptionScreens) ShowRuntimeStatus(outcome conversation.Outcome) {
	sessionID := o.session.current.ID
	o.tasks.session(runtimeStatusOperation,
		func(ctx context.Context) (approvalModes, error) { return readApprovalModes(ctx, o.service, sessionID) },
		func(result approvalModes, err error) {
			document := readerDocument{Title: "Status", Sections: []toolSection{{Title: "Session", Style: toolSectionParagraph, Text: sessionID}}}
			if warning := outcomeWarning(outcome); warning != "" {
				document.Sections = append(document.Sections, toolSection{
					Title: "Last run · " + string(outcome.Kind), Style: toolSectionParagraph, Text: warning + "\n" + outcome.Explanation(),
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
	approval := approvalModeTitle(modes.selected())
	if fallback := approvalModeTitle(modes.defaults.Mode); fallback != approval {
		approval += " in this session" + format.Separator + fallback + " by default"
	}
	discovery := profile.Discovery()
	limits := discovery.Limits
	return []toolSection{
		{Title: "Model and approvals", Style: toolSectionFacts, Facts: []fact{
			{"Model", modelLabel(options)},
			{"Approval mode", approval},
			{"Default policy", approvalPolicyDetail(modes.defaults.Gates)},
		}},
		{Title: "Runtime", Style: toolSectionFacts, Facts: []fact{
			{"Build", "flame " + discovery.Build},
			{"Caller", string(discovery.Actor.Kind) + " " + discovery.Actor.ID},
			{"Workspace access", string(discovery.WorkspaceAccess.Mode)},
			{"Limits", fmt.Sprintf("%d concurrent streams, %s per request", limits.MaxStreams, formatRuntimeBytes(limits.RequestBytes))},
			{"Protocol", discovery.Revision},
			{"Features", strings.Join(discovery.Features, ", ")},
		}},
	}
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
