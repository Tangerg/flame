package terminal

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/dustin/go-humanize"
)

type runOptionScreens struct {
	screenHost
	service   Runtime
	options   *authoring.RunOptions
	lifecycle *sessionLifecycle
	picker    *control.PickerDialog[protocol.ModelInfo]

	observing           func() bool
	displayOptions      func() authoring.RunOptions
	refreshSessionModel func()
	catalog             *models.Catalog
	refreshModels       func()
	showProviders       func()
	keys                keymap.Map
}

const manageProviders keymap.Action = "manage providers"

func (o *runOptionScreens) buildModelPicker() {
	theme := o.theme
	o.keys.Bind(manageProviders, input.Alt.Rune('p'))
	o.keys.SetPressOnly(manageProviders, true)
	o.picker = control.NewPickerDialog(control.PickerDialogConfig[protocol.ModelInfo]{
		Stack: o.stack, Title: modelsTitle, Verb: control.Always[protocol.ModelInfo]("choose"),
		PickerConfig: control.PickerConfig[protocol.ModelInfo]{
			Placeholder: "search models",
			Label:       func(model protocol.ModelInfo) string { return cmp.Or(model.Name, model.Model) },
			Aside:       func(model protocol.ModelInfo) text.Line { return text.Line{{Text: modelID(model)}} },
			Detail: func(model protocol.ModelInfo) string {
				if model.Deprecated {
					return "deprecated"
				}
				return ""
			},
			Key: func(model protocol.ModelInfo) string { return model.Provider + "\x00" + model.Model },
			Indicator: func(model protocol.ModelInfo) text.Line {
				return chosenMark(theme, o.isCurrentModel(model))
			},
			Empty: func() string {
				switch {
				case o.tasks.operations.Active(modelCatalogOperation):
					return "Loading models" + theme.Glyphs.Ellipsis
				case !o.catalog.Connected():
					return "No model provider is connected"
				case len(o.catalog.Models) == 0:
					return "No models available"
				}
				return ""
			},
			Preview: func(model protocol.ModelInfo, width int) kit.Stack {
				return modelPreview(theme, model, width)
			},
			Choose: o.selectSessionModel,
		},
		Hints: func() []control.Hint {
			return []control.Hint{{Key: control.FirstKey(&o.keys, manageProviders), Label: "providers", Action: manageProviders}}
		},
		Keys: &o.keys,
		Do: func(keymap.Action) bool {
			o.picker.Dialog.Dismiss()
			o.showProviders()
			return true
		},
	})
}

func modelID(model protocol.ModelInfo) string { return model.Provider + "/" + model.Model }

func modelPreview(theme kit.Theme, model protocol.ModelInfo, width int) kit.Stack {
	room := width - control.PreviewInset(theme.Glyphs)
	facts := control.PreviewLines(factLines(theme, modelFacts(model), room), theme.Glyphs)
	id := text.Of(modelID(model), theme.Strong)
	if control.ShowsAside(width, id.Width()) {
		return facts
	}
	// Put the model on a line of its own when splitting the name would
	// obscure the difference between two variants.
	var heading kit.Stack
	if id.Width() > width && text.Width(model.Provider+"/") <= width && text.Width(model.Model) <= width {
		heading = kit.Stack{
			kit.Split{Start: text.Of(model.Provider+"/", theme.Muted)},
			kit.Split{Start: text.Of(model.Model, theme.Strong)},
		}
	} else {
		for _, row := range id.Preview(width, control.MinPreviewRows, theme.Glyphs.Ellipsis) {
			heading = append(heading, kit.Split{Start: row})
		}
	}
	return append(heading, facts...)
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
	a.tasks.application(modelCatalogOperation, retry.UntilReached(a.runtime.ListModels), func(catalog models.Catalog, err error) {
		if err == nil || len(catalog.Providers) > 0 {
			a.catalog = catalog
		}
		a.presentCatalog()
		if err != nil {
			warnFailed(a.catalogNotices(), "load the models", err)
		}
	})
}

// catalogNotices is the open list of the catalog, or else the page.
func (a *app) catalogNotices() control.Notices {
	for _, dialog := range []*control.Dialog{a.screens.options.picker.Dialog, a.screens.modelConfig.page.Dialog} {
		if dialog.Open() {
			return dialog
		}
	}
	return a.sessions
}

func (a *app) presentCatalog() {
	a.presentOptions()
	a.screens.options.presentModels()
	a.screens.modelConfig.presentProviders()
}

func (o *runOptionScreens) isCurrentModel(model protocol.ModelInfo) bool {
	options := o.displayOptions()
	return model.Provider == options.Provider && model.Model == options.Model
}

func (o *runOptionScreens) selectSessionModel(model protocol.ModelInfo) {
	target := o.session.Session()
	o.lifecycle.runSessionChange(wording{doing: "changing the model", do: "change the model"}, editSession,
		func(ctx context.Context) (protocol.SessionDefaults, error) {
			return o.service.SetSessionDefaults(ctx, protocol.SetSessionDefaultsRequest{
				SessionID: target.ID, Version: target.Defaults.Version,
				Model: protocol.Set(protocol.SessionModel{Provider: model.Provider, Model: model.Model}),
			})
		},
		func(protocol.SessionDefaults) error {
			// The Session now owns the choice. A retained launch override would
			// outrank it here and follow the user into every other Session.
			o.options.Provider, o.options.Model, o.options.ReasoningEffort = "", "", ""
			o.refreshSessionModel()
			return nil
		},
	)
}

// The watch and the command receipt can arrive in either order.
// Highlight the model only when the composer actually changes.
func (a *app) refreshSessionModel() {
	previous := a.prompt.model
	a.presentOptions()
	if a.prompt.model == previous {
		return
	}
	if densityForShell(a.loop.Size()).usesMinimalPrompt() {
		a.status.Tell("Using " + a.displayOptions().Model)
		return
	}
	a.prompt.showNotice(promptNotice{modelChanged: true}, control.NoticeTime)
}

func (o *runOptionScreens) ChooseModel() {
	if o.observing() {
		o.Warn(errRunFirst.Error())
		return
	}
	if len(o.catalog.Providers) > 0 && !o.catalog.Connected() {
		o.showProviders()
		return
	}
	o.picker.Show(o.catalog.Models)
	o.selectCurrentModel()
	o.refreshModels()
}

func (o *runOptionScreens) selectCurrentModel() {
	if index := slices.IndexFunc(o.catalog.Models, o.isCurrentModel); index >= 0 {
		o.picker.Picker.List().Select(index)
	}
}

func (o *runOptionScreens) presentModels() {
	if !o.picker.Dialog.Open() {
		return
	}
	picker := o.picker.Picker
	first := picker.List().Len() == 0 && picker.Query().Empty()
	picker.List().SetItems(o.catalog.Models)
	if first {
		o.selectCurrentModel()
	}
}

func (o *runOptionScreens) ShowRuntimeStatus(outcome conversation.Outcome) {
	sessionID := o.session.Info.ID
	o.tasks.session(runtimeStatusOperation,
		func(ctx context.Context) (approvalModes, error) { return readApprovalModes(ctx, o.service, sessionID) },
		func(result approvalModes, err error) {
			document := readerDocument{Title: "Status", Sections: []toolSection{{Title: "Session", Style: toolSectionParagraph, Text: sessionID}}}
			if warning := outcomeWarning(outcome); warning != "" {
				document.Sections = append(document.Sections, toolSection{
					Title: "Last run · " + conversation.Ending(outcome.Kind), Style: toolSectionParagraph, Text: warning + "\n" + outcome.Diagnostic(),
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
			{"Limits", fmt.Sprintf("%d concurrent streams, %s per request", limits.MaxStreams, humanize.IBytes(uint64(limits.RequestBytes)))},
			{"Protocol", discovery.Revision},
			{"Features", strings.Join(discovery.Features, ", ")},
		}},
	}
}

func resolveApprovalRule(rules []protocol.Rule, identity string) (protocol.Rule, error) {
	return resolveByID(rules, identity, "approval rule", func(rule protocol.Rule) string { return rule.ID })
}

func approvalModeTitle[T ~string](mode T) string {
	switch protocol.ApprovalMode(mode) {
	case planMode:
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
