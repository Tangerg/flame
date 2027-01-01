package terminal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/dictation"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	finishVoice keymap.Action = "finish-voice"
	// voiceRows hold the state and the end of the recognized text.
	voiceRows = 4
)

type voiceCapture struct {
	dialog  *control.Dialog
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
		v.dialog.Content().Invalidate()
	}
}

func (a *app) startVoice() error {
	if a.stack.HasModal() || a.operations.Active(sessionChangeOperation) {
		return errors.New("return to the prompt before dictating")
	}
	if !a.shell.PromptFocused() {
		if err := a.shell.FocusPrompt(); err != nil {
			return fmt.Errorf("could not focus the prompt: %w", err)
		}
	}
	sessionID := a.session.Info.ID
	return a.captureVoice(a.composer.Controller(), func() bool { return a.session.Info.ID == sessionID }, a.status)
}

func (a *app) captureVoice(editor *base.Editor, current func() bool, to control.Notices) error {
	target := editor.Target()
	finish := make(chan struct{})
	v := &voiceCapture{finish: finish}
	content := scene.NewElement(scene.ElementConfig{
		Focusable: func() bool { return true }, Measure: layout.MeasureRows(func(int) int { return voiceRows }),
		Handle: control.OnKey(func(key input.Key) bool {
			if key.Is(input.Enter, 0) {
				v.stop()
			}
			return !key.Is(input.Esc, 0)
		}),
		Paint: func(frame scene.Frame) { v.draw(frame.View, a.prompt.theme) },
	})
	var stopClock func()
	v.dialog = a.stack.Dialog(control.DialogConfig{
		Title: "Voice input", Content: content, Columns: control.CompactDialogColumns,
		Hints: v.hints, Act: func(keymap.Action) { v.stop() }, Leave: "discard",
		Dismissed: func() {
			if stopClock != nil {
				stopClock()
			}
			a.operations.Cancel(voiceOperation)
			a.voice = nil
		},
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
				v.preview = reading.OneLine(partial)
				content.Invalidate()
			})
		})
	}, func(value string, err error) {
		canInsert := v.dialog.Foreground() && current() && target.Current(editor)
		v.dialog.Dismiss()
		switch {
		case err != nil:
			to.Warn(err.Error())
		case !canInsert:
			to.Warn("the draft has changed, the dictation was discarded")
		case len(editor.Text())-len(editor.Selected())+len(value) > authoring.MaxMessageTextBytes:
			to.Warn("the dictation does not fit into the prompt")
		default:
			editor.Insert(text.NormalizeLineEndings(value))
		}
	})
	if !started {
		v.dialog.Dismiss()
		return voiceOperation.busy()
	}
	return nil
}

func (v *voiceCapture) listening() bool { return v.finish != nil && !v.started.IsZero() }

func (v *voiceCapture) hints() []control.Hint {
	if !v.listening() {
		return nil
	}
	return []control.Hint{{Key: input.Chord{Code: input.Enter}.String(), Label: "insert", Action: finishVoice}}
}

func (v *voiceCapture) draw(view grid.View, theme kit.Theme) {
	state := "Starting…"
	switch {
	case v.finish == nil:
		state = "Finishing the transcription…"
	case v.listening():
		seconds := int(time.Since(v.started).Seconds())
		state = fmt.Sprintf("Listening  %d:%02d", seconds/60, seconds%60)
	}
	view.Text(0, 0, state, theme.Accent)
	if v.preview == "" {
		view.Text(0, 1, "The text goes into your draft.", theme.Subtle)
		return
	}
	width, height := view.Size()
	lines := text.Of(v.preview, theme.Text).Wrap(width)
	for i, line := range lines[max(0, len(lines)-height+1):] {
		line.Draw(view, 0, i+1)
	}
}
