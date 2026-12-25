package terminal

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/input"
)

type attentionPriority uint8

const (
	attentionInformational attentionPriority = iota + 1
	attentionActionRequired
	attentionFailure
)

type attentionSignal struct {
	priority     attentionPriority
	marker       string
	notification string
	supersedes   bool
}

type attentionCenter struct {
	focused bool
	unread  attentionSignal
}

func newAttentionCenter() attentionCenter {
	return attentionCenter{focused: true}
}

func (a *attentionCenter) Observe(event input.Event) bool {
	switch event := event.(type) {
	case input.FocusOut:
		a.focused = false
		return false
	case input.FocusIn:
		return a.focus()
	case input.Key:
		if event.Down() {
			return a.focus()
		}
	case input.Paste:
		return a.focus()
	case input.Mouse:
		if event.Action == input.MouseDown {
			return a.focus()
		}
	}
	return false
}

func (a *attentionCenter) focus() bool {
	cleared := a.unread.marker != ""
	a.focused = true
	a.unread = attentionSignal{}
	return cleared
}

func (a *attentionCenter) Raise(signal attentionSignal) bool {
	if a.focused || strings.TrimSpace(signal.marker) == "" {
		return false
	}
	if !signal.supersedes && a.unread.marker != "" && signal.priority < a.unread.priority {
		return false
	}
	a.unread = signal
	return true
}

func (a *attentionCenter) Marker() string { return a.unread.marker }

func (a *app) observeAttention(event input.Event) {
	if a.attention.Observe(event) {
		a.setWindowTitle()
	}
}

func (a *app) raiseAttention(signal attentionSignal) {
	if a.voice != nil && signal.priority == attentionActionRequired {
		a.voice.dialog.Dismiss()
	}
	if !a.attention.Raise(signal) {
		return
	}
	a.setWindowTitle()
	if a.settings.UI.Notifications && signal.notification != "" {
		if err := a.loop.Session().Notify(signal.notification); err != nil && !errors.Is(err, errors.ErrUnsupported) {
			a.stopWithError(fmt.Errorf("terminal notification: %w", err))
		}
	}
}

func (a *app) setWindowTitle() {
	title := "flame"
	if name := statusLineText(a.lifecycle.state.current.Title); name != "" {
		title += " — " + name
	}
	if marker := a.attention.Marker(); marker != "" {
		title += format.Separator + marker
	}
	if err := a.loop.Session().SetTitle(title); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		a.stopWithError(fmt.Errorf("terminal title: %w", err))
	}
}

// announceAway tells of sessions behind the one on the page. That one keeps its
// voice input and its own signals.
func (a *app) announceAway(asking []conversation.Session) {
	a.prompt.Element().Invalidate()
	if len(asking) == 0 {
		return
	}
	message := countedNoun(len(asking), "session") + " need your input"
	if len(asking) == 1 {
		message = cmp.Or(statusLineText(asking[0].Title), "1 session") + " needs your input"
	}
	a.raiseAttention(attentionSignal{priority: attentionInformational, marker: "action required", notification: message})
}

func interruptAttention(interrupts []conversation.Interrupt) attentionSignal {
	message := "flame needs your input"
	if len(interrupts) == 1 {
		switch interrupts[0].(type) {
		case conversation.Approval:
			message = "flame needs tool approval"
		case conversation.Question:
			message = "flame has a question"
		case conversation.PlanReview:
			message = "flame has a plan to review"
		}
	}
	return attentionSignal{priority: attentionActionRequired, marker: "action required", notification: message}
}

func outcomeAttention(outcome conversation.Outcome) attentionSignal {
	notification := outcomeNotification(outcome)
	if notification == "" {
		return attentionSignal{}
	}
	priority, marker := attentionInformational, "run complete"
	switch outcome.Kind {
	case runoutcome.Failed, runoutcome.Lost:
		priority, marker = attentionFailure, "run failed"
	case runoutcome.Completed:
	case runoutcome.Canceled:
		marker = "run canceled"
	default:
		marker = "run stopped"
	}
	return attentionSignal{priority: priority, marker: marker, notification: notification, supersedes: true}
}

func failureAttention() attentionSignal {
	return attentionSignal{priority: attentionFailure, marker: "run failed", notification: "flame run failed"}
}
