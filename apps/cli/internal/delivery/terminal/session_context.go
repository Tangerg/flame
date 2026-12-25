package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type sessionContextLease struct {
	retired bool
}

func newSessionContextLease() *sessionContextLease {
	return &sessionContextLease{}
}

func (s *sessionContextLease) retire() {
	if s != nil {
		s.retired = true
	}
}

func (s *sessionContextLease) current(candidate *sessionContextLease) bool {
	return s != nil && s == candidate && !s.retired
}

func (l *sessionLifecycle) canPreserveInterruptProjection(next *conversation.Conversation) bool {
	return l.prompts.review != nil && l.runs.conversation().Phase() == conversation.Waiting &&
		next != nil && next.Phase() == conversation.Waiting && l.runs.conversation().RunID() == next.RunID() &&
		conversation.InterruptsEqual(l.runs.conversation().Interrupts(), next.Interrupts())
}

func (l *sessionLifecycle) prepareSessionProjectionReplacement(next conversation.Session, projection sessionProjection) {
	if next.ID != l.state.current.ID || next.Workspace != l.state.current.Workspace {
		l.retireSessionContext()
		return
	}
	if !l.canPreserveInterruptProjection(projection.conversation) {
		l.prompts.dismiss()
	}
	source := projection.transcript.restoreReading(l.root.currentTranscript(), l.reader.source)
	l.reader.restoreSource(source)
}

func (l *sessionLifecycle) retireSessionContext() {
	l.state.context.retire()
	l.state.context = newSessionContextLease()
	l.root.dismissModals()
}

func (a *app) dismissModals() {
	if a.voice != nil {
		a.voice.dialog.Dismiss()
	}
	a.prompts.suspend()
	a.confirm.dismiss()
	a.reader.dismiss()
	a.search.dismiss()
	a.palette.dialog.Dismiss()
	if a.inputDialog != nil {
		a.inputDialog.Dismiss()
		a.inputDialog = nil
	}
	a.stashes.dialog.Dismiss()
	a.timeline.dialog.Dismiss()
	a.rollbacks.dialog.Dismiss()
	a.turnPicker.dialog.Dismiss()
	a.shellPicker.dialog.Dismiss()
	a.workspaceChoices.dialog.Dismiss()
	a.screens.options.picker.dialog.Dismiss()
	a.screens.modelConfig.dismiss()
	a.screens.approvals.modes.dialog.Dismiss()
	a.screens.approvals.rules.dialog.Dismiss()
	a.sessions.dismiss()
	a.queueEditor.dialog.Dismiss()
}
