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

func (s *sessionState) replacedBy(next conversation.View) bool {
	return s.Info.Key() != next.Info.Key() || s.Workspace != next.Workspace
}

func (l *sessionLifecycle) prepareReplacement(next conversation.View, transcript *transcriptView) {
	l.session.starting, l.session.cleared = false, false
	// A coalesced update or a new watch can go straight to the next Run.
	if pending := l.runs.execution.pendingCancel; pending != nil &&
		(pending.request.SessionKey != next.Info.Key() || pending.request.RunID != next.Info.ActiveRootID) {
		l.runs.releaseCancellation(pending)
	}
	if l.session.replacedBy(next) {
		l.retireSessionContext()
		return
	}
	if l.session.Info.ActiveRootID != next.Info.ActiveRootID || !conversation.InterruptsEqual(l.session.Interrupts, next.Interrupts) {
		l.runs.retireClosedAnswers(next.Interrupts)
		l.prompts.dismiss()
	}
	l.reader.restoreSource(transcript.restoreReading(l.root.currentTranscript(), l.reader.source))
}

func (l *sessionLifecycle) retireSessionContext() {
	l.session.context.retire()
	l.session.context = newSessionContextLease()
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
