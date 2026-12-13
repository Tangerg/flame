package terminal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/dictation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type voiceCapture struct {
	dialog  *presentationDialog
	finish  chan struct{}
	started time.Time
	preview string
}

func (v *voiceCapture) stop() {
	if v.started.IsZero() {
		v.dialog.Dismiss()
		return
	}
	if v.finish != nil {
		close(v.finish)
		v.finish = nil
		v.dialog.Controller().Content().Invalidate()
	}
}

func (a *app) startVoice() error {
	if a.stack.hasModal() || a.prompts.parked() != nil || a.operations.Active(sessionChangeOperation) {
		return errors.New("return to the prompt before dictating")
	}
	a.operations.Cancel(completionOperation)
	a.dismissCompletion()
	if !a.shell.PromptFocused() && !a.shell.FocusPrompt() {
		return errors.New("could not focus the prompt")
	}
	sessionID := a.lifecycle.state.current.ID
	return a.captureVoice(a.composer.Controller(), func() bool { return a.lifecycle.state.current.ID == sessionID }, a.message)
}

func (a *app) captureVoice(editor *base.Editor, current func() bool, notify func(string)) error {
	revision := editor.Revision()
	finish := make(chan struct{})
	v := &voiceCapture{finish: finish}
	content := scene.NewElement(scene.ElementConfig{
		Focusable: func() bool { return true },
		Handle: func(event scene.Event) scene.EventResult {
			if key, ok := event.Input().(input.Key); ok && key.Down() {
				switch {
				case key.Is(input.Esc, 0):
					v.dialog.Dismiss()
				case key.Is(input.Enter, 0):
					v.stop()
				}
				return scene.EventResult{Consumed: true}
			}
			return scene.EventResult{}
		},
		Paint: func(frame scene.Frame) {
			v.draw(frame, a.prompt.theme, firstKey(a.keys.application, voiceInput))
		},
	})
	var stopClock func()
	v.dialog = newPresentationDialog(&a.stack, kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title: "Voice input", Content: content,
			Dismissed: func() {
				if stopClock != nil {
					stopClock()
				}
				a.operations.Cancel(voiceOperation)
				a.voice = nil
			},
		},
		Scope: a.prompt.theme.Scope(), Glyphs: a.transcript.glyphs,
		Where: layout.Placement{Width: compactDialogWidth, Height: 7},
	})
	a.voice = v
	v.dialog.Show()
	started := a.tasks.application(voiceOperation, func(ctx context.Context) (string, error) {
		return dictation.Record(ctx, finish, func(partial string) {
			_ = a.tasks.deliver(ctx, func() {
				if a.voice != v || v.finish == nil {
					return
				}
				if v.started.IsZero() {
					v.started = time.Now()
					stopClock = a.every(time.Second, content.Invalidate)
				}
				v.preview = statusLineText(partial)
				content.Invalidate()
			})
		})
	}, func(value string, err error) {
		canInsert := v.dialog.foreground() && current() && editor.Revision() == revision
		v.dialog.Dismiss()
		switch {
		case err != nil:
			notify(statusLineText(err.Error()))
		case !canInsert:
			notify("draft changed, dictation discarded")
		case len(editor.Text())-len(editor.Selected())+len(value) > authoring.MaxMessageTextBytes:
			notify("dictation would exceed the prompt limit")
		default:
			editor.Insert(text.NormalizeLineEndings(value))
			notify("voice input added to draft")
		}
	})
	if !started {
		v.dialog.Dismiss()
		return voiceOperation.busy()
	}
	return nil
}

func (v *voiceCapture) draw(frame scene.Frame, theme kit.Theme, key string) {
	width, height := frame.Size()
	if width <= 0 || height <= 0 {
		return
	}
	state := "Starting voice input…"
	hint := "esc discard"
	switch {
	case v.finish == nil:
		state = "Finishing transcription…"
	case !v.started.IsZero():
		seconds := int(time.Since(v.started).Seconds())
		state = fmt.Sprintf("Listening  %d:%02d", seconds/60, seconds%60)
		hint = "enter insert   " + hint
		if key != "" {
			hint = key + " finish   " + hint
		}
	}
	frame.Text(0, 0, state, theme.Accent)
	if height > 1 {
		frame.Text(0, height-1, hint, theme.Subtle)
	}
	if height < 3 {
		return
	}
	if v.preview == "" {
		frame.Text(0, 1, "Text goes into your draft for review.", theme.Muted)
		return
	}
	lines := text.Of(v.preview, theme.Text).Wrap(width)
	for i, line := range lines[max(0, len(lines)-height+2):] {
		line.Draw(frame.View, 0, i+1)
	}
}
