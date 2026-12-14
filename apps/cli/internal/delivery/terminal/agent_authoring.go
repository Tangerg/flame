package terminal

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/core/layout"
)

func (a *app) agentDraftCurrent(d *agentDashboard) func() bool {
	target := d.target
	return func() bool {
		return a.sessions.dashboardOpen() && a.sessions.pane.dashboard == d && d.target == target
	}
}

func (a *app) dictateAgentPrompt(d *agentDashboard) error {
	if a.prompts.parked() != nil || a.operations.Active(sessionChangeOperation) {
		return errors.New("finish the current session action before dictating")
	}
	d.completion.dismiss()
	_ = d.editor.Element().RequestFocusFirst()
	return a.captureVoice(d.editor.Controller(), a.agentDraftCurrent(d), d.notice)
}

func (a *app) showAgentHistory(d *agentDashboard) error {
	if !d.editor.Controller().Empty() {
		return errors.New("finish the current draft before opening prompt history")
	}
	current := a.agentDraftCurrent(d)
	picker := a.newPromptHistory(func(message authoring.Message) {
		if !current() || !d.editor.Controller().Empty() {
			d.notice("agent draft changed · reopen history")
			return
		}
		d.replaceDraft(message)
		_ = d.editor.Element().RequestFocusFirst()
	})
	d.inputDialog = picker.dialog
	return a.openPromptHistory(picker)
}

func (d *agentDashboard) attachFile(path string) error {
	insertion, err := d.editor.resolveAttachment(path)
	if err != nil {
		return err
	}
	d.editor.attach(insertion.item, nil)
	d.notice(insertion.notice())
	return nil
}

func (a *app) chooseAgentAttachment(d *agentDashboard) error {
	resolver := d.editor.attachments
	if resolver == nil {
		return errors.New("attachments are unavailable in this session")
	}
	d.completion.dismiss()
	current := a.agentDraftCurrent(d)
	slot := latestSlot()
	const title = "Attach local file"
	var chooser *pickerDialog[attachment.PathMatch]
	search := func(query string) {
		chooser.picker.SetItems(nil)
		chooser.dialog.SetTitle(title + " · searching")
		a.tasks.session(slot, func(ctx context.Context) ([]attachment.PathMatch, error) {
			return resolver.Complete(ctx, query)
		}, func(matches []attachment.PathMatch, err error) {
			if !chooser.dialog.Open() {
				return
			}
			if err != nil {
				chooser.dialog.SetTitle(title + " · " + statusLineText(err.Error()))
				return
			}
			chooser.dialog.SetTitle(title)
			chooser.picker.SetItems(matches)
		})
	}
	chooser = newPickerDialog(pickerDialogConfig[attachment.PathMatch]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs,
		title: title, search: "search local files", queryChanged: search,
		where:     layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label:     func(match attachment.PathMatch) string { return match.Path },
		detail:    func(match attachment.PathMatch) string { return match.Detail },
		dismissed: func() { a.operations.Cancel(slot) },
		choose: func(match attachment.PathMatch) {
			if !current() {
				d.notice("agent selection changed · choose the file again")
				return
			}
			_ = d.editor.Element().RequestFocusFirst()
			if err := d.attachFile(match.Path); err != nil {
				d.notice(err.Error())
			}
		},
	})
	d.inputDialog = chooser.dialog
	chooser.show(nil)
	search("")
	return nil
}
