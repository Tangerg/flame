package terminal

import (
	"fmt"
	"image"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type promptView struct {
	theme      kit.Theme
	box        kit.Box
	composer   *promptComposer
	completion *promptCompletion
	interrupts *interruptPrompts
	transcript *transcriptView
	rows       *scene.Group
	keys       *keymap.Map
	pending    *keymap.Matcher
	focus      *keymap.Map
	multiline  bool
	busy       bool
	queue      *queueView
	notice     string
	stopNotice func()
}

func newPromptView(theme kit.Theme, glyphs kit.Glyphs, router *keyRouter, composer *promptComposer, options authoring.RunOptions) *promptView {
	p := &promptView{
		theme: theme, composer: composer, keys: router.application, pending: &router.pending, focus: base.DefaultFocusKeys(),
		box: kit.Box{Theme: theme, Glyphs: glyphs, Padding: layout.Symmetric(0, 1), FooterAlign: layout.End},
	}
	help := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { p.drawHints(frame.View) }})
	p.rows = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: composer.Editor.Element()}, {Element: help}},
		Element: scene.ElementConfig{
			Autofocus: true,
			Measure:   layout.MeasureRows(p.HeightForWidth),
			Paint:     p.drawPanel,
		},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			if space.Y <= 1 {
				if p.interrupts.parked() != nil {
					return []image.Rectangle{{}, {Max: space}}
				}
				return []image.Rectangle{{Max: space}, {}}
			}
			panelSize := image.Pt(space.X, space.Y-1)
			editor := p.box.InnerRect(panelSize)
			if p.interrupts.parked() != nil {
				editor = image.Rectangle{}
			}
			return []image.Rectangle{editor, grid.Area(0, panelSize.Y, space.X, 1)}
		},
	})
	p.SetOptions(options)
	return p
}

func (p *promptView) Element() scene.Element { return p.rows.Element() }

func (p *promptView) HeightForWidth(width int) int {
	if p.interrupts != nil && p.interrupts.parked() != nil {
		return promptPaneMinRows
	}
	overhead := p.box.Overhead()
	return layout.Sum(p.composer.Editor.HeightForWidth(max(width-overhead.X, 0)), overhead.Y, 1)
}

func (p *promptView) SetOptions(options authoring.RunOptions) { p.box.Footer = modelLabel(options) }
func (p *promptView) SetBusy(busy bool)                       { p.busy = busy }

func (p *promptView) flash(label string, duration time.Duration) {
	p.clearNotice()
	p.notice = label
	p.stopNotice = p.composer.after(duration, func() {
		p.notice, p.stopNotice = "", nil
		p.Element().Invalidate()
	})
	p.Element().Invalidate()
}

func (p *promptView) clearNotice() {
	if p.stopNotice != nil {
		p.stopNotice()
		p.notice, p.stopNotice = "", nil
		p.Element().Invalidate()
	}
}

func (p *promptView) drawPanel(frame scene.Frame) {
	width, height := frame.Size()
	if height <= 1 {
		return
	}
	box := p.box
	if p.Element().FocusedWithin() {
		box.Title = pendingKeySequenceHint(p.keys, p.pending.Keys())
		box.Theme.Border = p.theme.Accent
	}
	parked := p.interrupts.parked()
	queued := len(p.queue.snapshot.Waiting())
	switch {
	case box.Title != "":
	case p.notice != "":
		box.Title = p.notice
	case parked != nil:
		box.Title, box.Theme.Border = "Waiting for you", p.theme.Warning
	case p.composer.recall != nil:
		offset, total := p.composer.recall.Position()
		box.Title = fmt.Sprintf("History %d/%d", total-offset+1, total)
	case queued > 0:
		box.Title = fmt.Sprintf("%d queued", queued)
	case p.busy:
		box.Title = "Follow-up"
	}
	if p.multiline && parked == nil {
		box.Footer = joinStatusLabels("Multiline", box.Footer)
	}
	if box.Title == "" && p.composer.Controller().Empty() {
		if count := p.composer.workbench.StashCount(); count > 0 {
			box.Title = fmt.Sprintf("%d stashed · %s restore", count, firstKey(p.keys, stashPrompt))
		}
	}
	if !p.transcript.scroll.FollowingEnd() && p.transcript.content.Len() > 0 && parked == nil {
		box.Footer = box.Glyphs.Descending + " " + firstKey(p.keys, scrollBottom) + " latest"
	}
	inner := box.Draw(frame.View.Sub(grid.Area(0, 0, width, height-1)))
	if parked != nil {
		label := p.interrupts.approvalPane.title
		if parked == p.interrupts.questionDialog {
			_, field, _ := p.interrupts.questionnaire.Current()
			label = field.Prompt
		}
		kit.Label{Text: statusLineText(label), Style: p.theme.Strong, Ellipsis: box.Glyphs.Ellipsis}.Draw(inner)
	}
}

func firstKey(keys *keymap.Map, action keymap.Action, earlier ...*keymap.Map) string {
	if bindings := keys.KeysAfter(action, earlier...); len(bindings) > 0 {
		return bindings[0].String()
	}
	return ""
}

func (p *promptView) drawHints(view grid.View) {
	hints := kit.Hints{Theme: p.theme, Separator: "   "}
	defer hints.Draw(view)
	hint := hints.Add
	action := func(binding keymap.Action, label string) { hint(firstKey(p.keys, binding), label) }
	t := p.transcript
	if t.Focused() {
		if firstKey(t.keys, toggleFolds) != "" {
			hint("VIM", "j/k move")
		}
		target := "prompt"
		if parked := p.interrupts.parked(); parked != nil {
			target = "approval"
			if parked == p.interrupts.questionDialog {
				target = "question"
			}
		}
		hint(firstKey(t.keys, transcriptPrompt), target)
		if t.selectedID() != 0 {
			details := t.selectedDisclosure()
			switch details {
			case disclosureCollapsed:
				hint(firstKey(t.keys, base.Expand), "expand")
			case disclosureExpanded:
				hint(firstKey(t.keys, base.Collapse), "collapse")
			case disclosureFixed:
				hint(firstKey(t.keys, toggleDetails), "read")
			}
			if _, ok := t.selectedBlock().(*markdownBlock); ok {
				hint(firstKey(t.keys, openSource), "source")
			}
			hint(firstKey(t.keys, previousTurn), "previous")
			hint(firstKey(t.keys, nextTurn), "next")
			if details != disclosureFixed {
				hint(firstKey(t.keys, openReader), "reader")
			}
			hint(firstKey(t.keys, base.Copy), "copy")
		}
		action(searchTranscript, "find")
		action(showShortcuts, "keys")
		return
	}
	if !p.Element().FocusedWithin() {
		return
	}
	if p.completion.popup.Open() {
		hint(p.completion.navigationKeys(), "select")
		hint(p.completion.acceptKey(), "complete")
		action(base.Dismiss, "dismiss")
		return
	}
	empty := p.composer.Controller().Empty()
	queued := len(p.queue.snapshot.Waiting())
	if p.busy {
		if _, ok := p.queue.snapshot.Next(); empty && ok {
			action(sendPrompt, "send next")
		} else {
			action(sendPrompt, "queue")
		}
	} else {
		action(sendPrompt, "send")
	}
	if p.composer.recall != nil {
		hint("up/down", "history")
		action(base.Dismiss, "restore")
		action(scrollPageUp, "older")
		action(scrollPageDown, "newer")
		return
	}
	if p.busy {
		if !empty {
			action(steerPrompt, "steer")
			action(cancelRun, "clear")
		} else {
			action(cancelRun, "cancel")
		}
	}
	if !empty || p.multiline {
		action(insertNewline, "newline")
	}
	if !empty {
		action(stashPrompt, "stash")
		action(toggleMultiline, "multiline")
		action(editPrompt, "edit")
	} else if queued > 0 {
		hint("up", "queue")
	} else if t.content.Len() > 0 {
		hint(firstKey(p.focus, base.FocusNext, p.keys), "read")
		hint("up", "history")
	}
	if queued > 0 {
		action(manageQueue, "queue")
	}
	if p.busy {
		action(showDashboard, "agents")
	}
	action(commandPalette, "commands")
	action(showShortcuts, "keys")
	action(voiceInput, "voice")
	action(showSessions, "sessions")
	if !p.busy {
		action(showDashboard, "agents")
	}
	action(chooseModel, "model")
}
