package terminal

import (
	"fmt"
	"image"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type promptLineNumbers struct{ kit.LineNumbers }

func (n promptLineNumbers) Width(lines int) int {
	if lines <= composerMaxRows {
		return 0
	}
	return n.LineNumbers.Width(lines)
}

type promptView struct {
	theme      kit.Theme
	box        kit.Box
	composer   *promptComposer
	newEditor  func() *kit.Editor
	completion *promptCompletion
	interrupts *interruptPrompts
	approvals  *approvalScreens
	transcript *transcriptView
	rows       *scene.Group
	keys       *keymap.Map
	reading    *keymap.Map
	pending    *keymap.Matcher
	focus      *keymap.Map
	model      string
	footer     scene.Snapshot[promptFooter]
	activate   func(keymap.Action)
	read       func(keymap.Action) bool
	multiline  bool
	actions    func() promptActions
	queue      *queueView
	notice     string
	stopNotice func()

	suggestion       scene.Snapshot[shownSuggestion]
	hiddenSuggestion base.EditTarget
	paste            *pastePreview
}

func newPromptView(theme kit.Theme, glyphs kit.Glyphs, router *keyRouter, composer *promptComposer, options authoring.RunOptions) *promptView {
	p := &promptView{
		theme: theme, composer: composer, keys: router.application, reading: router.reading, pending: &router.pending, focus: base.DefaultFocusKeys(),
		box: kit.Box{Theme: theme, Glyphs: glyphs, Padding: layout.Symmetric(0, 1)},
	}
	help := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { p.drawHints(frame.View) }})
	p.rows = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: composer.Editor.Element()}, {Element: help}},
		Element: scene.ElementConfig{
			Autofocus: true,
			Measure:   layout.MeasureRows(p.HeightForWidth),
			Paint:     p.drawPanel,
			Preview:   p.previewEditor,
			Handle:    p.handleFooter,
		},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			if space.Y <= 1 {
				editor, _ := p.compactEditor(space, p.interrupts.shortcut())
				return []image.Rectangle{editor, {}}
			}
			panelSize := image.Pt(space.X, space.Y-1)
			editor := p.box.InnerRect(panelSize)
			return []image.Rectangle{editor, grid.Area(0, panelSize.Y, space.X, 1)}
		},
	})
	p.SetOptions(options)
	return p
}

func (p *promptView) bindEditor() {
	c := p.composer
	editor := c.Controller()
	stopCompletion := p.completion.popup.Bind(editor, p.completion.lookup)
	stopDraft := editor.Session().Subscribe(func(base.ChangeMap) {
		p.clearNotice()
		p.paste = nil
		c.recall = nil
		c.scheduleDraftPersistence()
	})
	c.stopObserving = func() {
		stopCompletion()
		stopDraft()
	}
}

func (p *promptView) showEditor(draft promptDraft) {
	c := p.composer
	focused := c.Element().FocusedWithin()
	c.stopObserving()
	items := p.rows.Items()
	items[0].Element = draft.editor.Element()
	if err := p.rows.Replace(func(func()) {
		c.Editor = draft.editor
	}, scene.GroupItems{Group: p.rows, Items: items}); err != nil {
		panic(err)
	}
	// Edit targets expire on detach. A rejected steer may also have restored
	// files to the suspended editor while history was visible.
	p.paste = nil
	p.hiddenSuggestion = base.EditTarget{}
	if draft.revision == c.Controller().Revision() {
		if draft.foldedPaste != "" {
			p.paste = &pastePreview{target: c.Controller().Target(), label: draft.foldedPaste}
		}
		if draft.suggestionHidden {
			p.hiddenSuggestion = c.Controller().Target()
		}
	}
	p.bindEditor()
	c.cleared()
	if focused {
		if err := c.Element().RequestFocusFirst(); err != nil {
			c.notify("could not focus the prompt: " + err.Error())
		}
	}
}

func (p *promptView) Element() scene.Element { return p.rows.Element() }

func (p *promptView) HeightForWidth(width int) int {
	if p.pasteCollapsed() {
		return promptPaneMinRows
	}
	overhead := p.box.Overhead()
	return layout.Sum(p.composer.Editor.HeightForWidth(max(width-overhead.X, 0)), overhead.Y, 1)
}

func (p *promptView) SetOptions(options authoring.RunOptions) { p.model = modelLabel(options) }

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
	review := p.interrupts.shortcut()
	// A one-row panel still shows the keyboard hint.
	staged := p.footer.Stage(frame, promptFooter{review: review})
	if height <= 1 {
		footer := promptFooter{review: review}
		editor, label := p.compactEditor(image.Pt(width, height), footer.review)
		footer.editor = editor
		if label != "" {
			area := grid.Area(editor.Max.X, 0, width-editor.Max.X, 1)
			frame.Text(area.Min.X, 0, label, reviewShortcutStyle(p.theme))
			footer.controls = append(footer.controls, footerControl{action: openReview, area: area})
		}
		staged.Set(footer)
		return
	}
	box := p.box
	if p.Element().FocusedWithin() {
		box.Title = pendingKeySequenceHint(p.keys, p.pending.Keys())
		box.Theme.Border.FG = p.theme.Border.FG.Blend(p.theme.Accent.FG, 0.6)
	}
	queued := len(p.queue.snapshot.Waiting())
	showSearch := false
	switch {
	case box.Title != "":
	case p.notice != "":
		box.Title = p.notice
	case p.transcript.search.Query() != "":
		showSearch = true
	case review.dialog != nil && p.transcript.Focused():
		box.Title, box.Theme.Border = "Waiting for you", p.theme.Warning
	case p.transcript.Focused() && p.transcript.selectedID() != 0:
		t := p.transcript
		box.Title = fmt.Sprintf("Reading %d/%d", t.content.BlockIndex(t.selectedID())+1, t.content.Len())
	case p.composer.recall != nil:
		offset, total := p.composer.recall.Position()
		box.Title = fmt.Sprintf("History %d/%d", total-offset+1, total)
	case queued > 0:
		box.Title = fmt.Sprintf("%d queued", queued)
	case p.actions().active:
		box.Title = "Follow-up"
	case p.completion.popup.Pending():
		box.Title = "Finding files"
	}
	if !showSearch && box.Title == "" && p.composer.Controller().Empty() {
		if count := p.composer.workbench.StashCount(); count > 0 {
			box.Title = countedNoun(count, "stashed prompt")
		}
	}
	if box.Title != "" {
		box.Title = " " + box.Title + " "
	}
	box.Draw(frame.View.Sub(grid.Area(0, 0, width, height-1)))
	if height >= 3 && width >= 5 {
		staged.Set(p.drawFooter(frame, showSearch, review))
	}
}

func (p *promptView) reviewKey() input.Chord {
	if !p.completion.popup.Open() && !p.completion.popup.Pending() && len(p.focus.KeysAfter(base.FocusNext, p.keys)) > 0 {
		return input.Chord{Code: input.Tab}
	}
	// The model picker is unavailable during review. Leave other bindings intact.
	prev := input.Shift.With(input.Tab)
	if action, _ := p.keys.Action(prev); action == chooseModel || len(p.focus.KeysAfter(base.FocusPrev, p.keys)) > 0 {
		return prev
	}
	return input.Chord{}
}

func (p *promptView) reviewLabel(review reviewShortcut) string {
	if p.transcript.Focused() {
		return firstKey(p.transcript.keys, transcriptPrompt, p.reading) + " " + review.label
	}
	if key := p.reviewKey(); key.Code != 0 {
		return key.String() + " " + review.label
	}
	return review.label
}

func (p *promptView) compactEditor(space image.Point, review reviewShortcut) (image.Rectangle, string) {
	if review.dialog == nil {
		return image.Rectangle{Max: space}, ""
	}
	label := " " + p.reviewLabel(review)
	space.X = max(1, space.X-text.Width(label))
	return image.Rectangle{Max: space}, label
}

type footerControl struct {
	action keymap.Action
	area   image.Rectangle
}

type promptFooter struct {
	editor   image.Rectangle
	paste    *pastePreview
	entry    *transcriptEntry
	review   reviewShortcut
	query    string
	controls []footerControl
}

func (p *promptView) drawFooter(frame scene.Frame, showSearch bool, review reviewShortcut) promptFooter {
	width, height := frame.Size()
	footer := promptFooter{editor: p.box.InnerRect(image.Pt(width, height-1)), review: review}
	if p.pasteCollapsed() {
		footer.paste = p.paste
	}
	const inset = 2
	left, right := inset, width-inset
	row := height - 2
	add := func(action keymap.Action, label string, style grid.Style) {
		if action == openReview {
			label = text.Of(label, style).Truncate(max(0, right-left-2), p.box.Glyphs.Ellipsis).String()
		}
		line := text.Of(" "+label+" ", style)
		if label == "" || line.Width() > right-left {
			return
		}
		x := left
		if action == chooseModel {
			x = right - line.Width()
		}
		area := grid.Area(x, row, line.Width(), 1)
		line.Draw(frame.View, x, row)
		footer.controls = append(footer.controls, footerControl{action: action, area: area})
		left = area.Max.X + 1
	}
	parked := review.dialog != nil
	t := p.transcript
	if showSearch {
		row = 0
		footer.query = t.search.Query()
		content := t.content.Layout()
		position := p.box.Glyphs.Ellipsis
		if !t.search.Pending(content) {
			position = fmt.Sprintf("%d/%d", t.content.CurrentMatch(content)+1, t.content.MatchCount(content))
		}
		query := text.Of(statusLineText(footer.query), p.theme.Text).Truncate(max(width/3, 1), p.box.Glyphs.Ellipsis)
		add(searchTranscript, "Find "+query.String()+"  "+position, p.theme.Accent)
		add(previousMatch, p.box.Glyphs.Ascending+" prev", p.theme.Text)
		add(nextMatch, p.box.Glyphs.Descending+" next", p.theme.Text)
		add(clearSearch, "esc clear", p.theme.Accent)
		row, left = height-2, inset
	}
	if parked {
		if t.Focused() && !showSearch {
			footer.controls = append(footer.controls, footerControl{action: openReview, area: grid.Area(0, 0, width, 1)})
		}
		add(openReview, p.reviewLabel(footer.review), reviewShortcutStyle(p.theme))
	}
	if !t.scroll.FollowingEnd() && t.content.Len() > 0 {
		label := "latest"
		if width >= 64 {
			label = firstKey(p.keys, scrollBottom) + " " + label
		}
		add(scrollBottom, p.box.Glyphs.Descending+" "+label, p.theme.Accent)
	}
	if parked {
		add(openReview, p.interrupts.requestLabel(), p.theme.Text)
	}
	if t.Focused() && t.selectedID() != 0 {
		footer.entry = t.entries[t.selectedID()]
		if !parked {
			add(quoteSelection, "Quote", p.theme.Accent)
			if user, ok := t.userTurn(t.selectedID()); ok && user.prompt != "" {
				add(reusePrompt, "Reuse text", p.theme.Accent)
			}
		}
		add(base.Copy, "Copy", p.theme.Text)
		add(openReader, "Read full", p.theme.Text)
		if _, ok := t.selectedBlock().(*markdownBlock); ok {
			add(openSource, "Markdown", p.theme.Text)
		}
		if _, ok := t.selectedBlock().(*toolBlock); ok {
			add(copyMetadata, "Copy command/path", p.theme.Text)
		}
		switch t.selectedDisclosure() {
		case disclosureCollapsed:
			add(base.Expand, "Expand", p.theme.Accent)
		case disclosureExpanded:
			add(base.Collapse, "Collapse", p.theme.Accent)
		}
	}
	if !parked && !t.Focused() && p.multiline {
		add(toggleMultiline, "Multiline", p.theme.Accent)
	}
	modes := p.approvals.current
	style := p.theme.Muted
	switch modes.selected() {
	case "plan", string(protocol.ApprovalModeAuto):
		style = p.theme.Accent
	case string(protocol.ApprovalModeYolo):
		style = p.theme.Warning
	}
	add(approvalMode, firstKey(p.keys, approvalMode)+" "+modes.label(), style)
	if !parked && !t.Focused() {
		if count := len(p.composer.Controller().Elements()); count > 0 {
			add(manageAttachments, countedNoun(count, attachmentNoun)+" · "+firstKey(p.keys, manageAttachments)+" manage", p.theme.Context)
		} else if attach := firstKey(p.keys, attachFile) + " attach"; right-left >= text.Width(p.model)+text.Width(attach)+5 {
			add(attachFile, attach, p.theme.Muted)
		}
		if right-left >= 8 {
			model := text.Of(p.model, p.theme.Muted).Truncate(right-left-2, p.box.Glyphs.Ellipsis)
			add(chooseModel, model.String(), p.theme.Muted)
		}
	}
	return footer
}

func (p *promptView) previewEditor(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	shown, ok := event.Read(&p.footer)
	if !ok || !mouse.Pos.In(shown.editor) {
		return event.Result(false)
	}
	if shown.paste != nil {
		if shown.paste == p.paste && p.pasteCollapsed() {
			p.expandPaste()
			if err := p.composer.Controller().Element().RequestFocus(); err != nil {
				p.composer.notify(err.Error())
			}
		}
		return event.Result(true)
	}
	if suggestion, ok := event.Read(&p.suggestion); ok && mouse.Pos.Y == shown.editor.Min.Y {
		x := mouse.Pos.X - shown.editor.Min.X - text.Width(p.composer.Prompt())
		if x >= suggestion.start && x < suggestion.end {
			p.useSuggestion(suggestion)
			return event.Result(true)
		}
	}
	return event.Result(false)
}

func (p *promptView) resumeReview() {
	if shown, ok := p.footer.Presented(p.Element()); ok {
		p.interrupts.resumeReview(shown.review)
	}
}

func (p *promptView) handleFooter(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	if footer, shown := event.Read(&p.footer); shown {
		if footer.entry != nil && (!p.transcript.Focused() || footer.entry != p.transcript.entries[p.transcript.selectedID()]) {
			return event.Result(true)
		}
		for _, control := range footer.controls {
			if !mouse.Pos.In(control.area) {
				continue
			}
			if control.action == openReview {
				p.interrupts.resumeReview(footer.review)
				return event.Result(true)
			}
			if control.area.Min.Y == 0 && footer.query != p.transcript.search.Query() {
				return event.Result(true)
			}
			if footer.entry != nil && control.action != approvalMode && control.action != scrollBottom {
				p.read(control.action)
			} else {
				p.activate(control.action)
			}
			return event.Result(true)
		}
	}
	return event.Result(false)
}

func firstKey(keys *keymap.Map, action keymap.Action, earlier ...*keymap.Map) string {
	if bindings := keys.KeysAfter(action, earlier...); len(bindings) > 0 {
		return bindings[0].String()
	}
	return ""
}

func (p *promptView) drawHints(view grid.View) {
	if w, h := view.Size(); w >= 32 {
		view = view.Sub(grid.Area(2, 0, w-3, h))
	}
	hints := kit.Hints{Theme: p.theme, Separator: "   "}
	defer hints.Draw(view)
	hint := hints.Add
	action := func(binding keymap.Action, label string) { hint(firstKey(p.keys, binding), label) }
	t := p.transcript
	if t.Focused() {
		transcriptKey := func(action keymap.Action) string { return firstKey(t.keys, action, p.reading) }
		if transcriptKey(toggleFolds) != "" {
			hint("VIM", "j/k move")
		}
		if !p.interrupts.parked() {
			hint(transcriptKey(transcriptPrompt), "prompt")
		} else if t.search.Query() == "" && !t.selection.Active() {
			action(base.Dismiss, "draft")
		}
		if t.selectedID() != 0 {
			details := t.selectedDisclosure()
			switch details {
			case disclosureCollapsed:
				hint(transcriptKey(base.Expand), "expand")
			case disclosureExpanded:
				hint(transcriptKey(base.Collapse), "collapse")
			case disclosureFixed:
				hint(transcriptKey(toggleDetails), "read")
			}
			if _, ok := t.selectedBlock().(*markdownBlock); ok {
				hint(transcriptKey(openSource), "source")
			}
			if !p.interrupts.parked() {
				hint(transcriptKey(quoteSelection), "quote")
				if user, ok := t.userTurn(t.selectedID()); ok && user.prompt != "" {
					hint(transcriptKey(reusePrompt), "reuse")
				}
			}
			hint(transcriptKey(previousTurn), "previous")
			hint(transcriptKey(nextTurn), "next")
			if details != disclosureFixed {
				hint(transcriptKey(openReader), "reader")
			}
			hint(transcriptKey(base.Copy), "copy")
		}
		action(searchTranscript, "find")
		action(showShortcuts, "keys")
		return
	}
	if !p.Element().FocusedWithin() {
		return
	}
	if _, _, selected := p.composer.Controller().Selection(); selected {
		action(sendPrompt, "replace with newline")
		hint(firstKey(p.composer.Controller().Keys(), base.Copy, p.keys), "copy")
		action(base.Dismiss, "deselect")
		if p.composer.recall == nil {
			action(stashPrompt, "stash")
		}
		return
	}
	if p.completion.popup.Open() {
		hint(p.completion.navigationKeys(), "select")
		hint(p.completion.acceptKey(), "complete")
		action(base.Dismiss, "dismiss")
		return
	}
	if p.completion.popup.Pending() {
		action(base.Dismiss, "dismiss")
		return
	}
	empty := p.composer.Controller().Empty()
	queued := len(p.queue.snapshot.Waiting())
	parked := p.interrupts.parked()
	actions := p.actions()
	if actions.deferred {
		if _, ok := p.queue.snapshot.Next(); actions.active && !parked && empty && ok {
			action(sendPrompt, "send next")
		} else if !parked || !empty {
			action(sendPrompt, "queue")
		}
	} else {
		action(sendPrompt, "send")
	}
	if empty && p.composer.workbench.StashCount() > 0 {
		action(stashPrompt, "restore")
	}
	if p.pasteCollapsed() {
		keys := p.composer.Controller().Keys()
		hint(firstKey(keys, base.MoveRight, p.keys), "expand")
		hint(firstKey(keys, base.Undo, p.keys), "undo paste")
	}
	if p.composer.recall != nil {
		hint("up/down", "history")
		action(base.Dismiss, "restore")
		if p.composer.stashEditor() == p.composer.Controller() {
			action(stashPrompt, "stash preview")
		} else {
			action(stashPrompt, "stash original")
		}
		action(scrollPageUp, "older")
		action(scrollPageDown, "newer")
		return
	}
	if parked {
		if t.search.Query() == "" && p.suggest().suffix == "" {
			action(base.Dismiss, "read")
		}
		if !empty {
			action(insertNewline, "newline")
			action(stashPrompt, "stash")
		}
		action(searchTranscript, "find")
		action(showShortcuts, "keys")
		return
	}
	if actions.preparing {
		action(cancelRun, "cancel")
	} else if actions.active {
		if !empty {
			if actions.canSteer {
				action(steerPrompt, "steer")
			}
			action(cancelRun, "clear")
		} else {
			action(cancelRun, "cancel")
		}
		if entry, _ := t.liveEntry(); entry != nil {
			action(showLiveOutput, "live")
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
	if actions.active {
		action(showDashboard, "agents")
	}
	action(commandPalette, "commands")
	action(showShortcuts, "keys")
	action(voiceInput, "voice")
	action(showSessions, "sessions")
	if !actions.active {
		action(showDashboard, "agents")
	}
	action(chooseModel, "model")
}
