package terminal

import "errors"

func (a *app) agentDraftCurrent(d *agentDashboard) func() bool {
	target := d.target
	return func() bool {
		return a.sessions.dashboardOpen() && a.sessions.pane.dashboard == d && d.target == target
	}
}

func (a *app) dictateAgentPrompt(d *agentDashboard) error {
	if a.operations.Active(sessionChangeOperation) {
		return errors.New("finish the current session action before dictating")
	}
	if err := d.editor.Element().RequestFocusFirst(); err != nil {
		return err
	}
	return a.captureVoice(d.editor.Controller(), a.agentDraftCurrent(d), d.notices)
}

func (a *app) showAgentHistory(d *agentDashboard) error {
	if !d.editor.Controller().Empty() {
		return errors.New("finish the current draft before opening prompt history")
	}
	current := a.agentDraftCurrent(d)
	dialog, err := a.promptHistoryDialog(promptDraft{}, func(entry historyEntry) {
		if !current() || !d.editor.Controller().Empty() {
			d.notices.warn("the draft has changed, open the history again")
			return
		}
		if d.focusEditor() {
			d.replaceDraft(entry.message)
		}
	}, nil)
	d.inputDialog = dialog
	return err
}

func (d *agentDashboard) attachFile(path string) error {
	insertion, err := d.editor.resolveAttachment(path)
	if err != nil {
		return err
	}
	d.editor.attach(insertion.item, nil)
	d.notices.tell(insertion.notice())
	return nil
}

func (a *app) chooseAgentAttachment(d *agentDashboard) error {
	resolver := d.editor.attachments
	if resolver == nil {
		return errors.New("attachments are unavailable in this session")
	}
	current := a.agentDraftCurrent(d)
	d.inputDialog = a.attachmentDialog(resolver, func(path string) {
		if !current() {
			d.notices.warn("another agent is selected now, choose the file again")
			return
		}
		if d.focusEditor() {
			if err := d.attachFile(path); err != nil {
				d.notices.warn(err.Error())
			}
		}
	})
	return nil
}
