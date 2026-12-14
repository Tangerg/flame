package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const historyPanelRows = 5

type promptHistoryCursor = base.HistoryCursor[authoring.Message, base.EditorSnapshot]

type historyEntry struct {
	cursor  promptHistoryCursor
	message authoring.Message
}

func (p *promptView) historyPanel() scene.Element {
	type panel struct {
		owner *promptHistoryCursor
		rows  []historyEntry
	}
	var shown scene.Snapshot[panel]
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			if p.composer.recall == nil {
				return
			}
			frame.Fill(frame.Bounds(), p.theme.Surface)
			box := kit.Box{Theme: p.theme, Glyphs: p.box.Glyphs, Title: "Prompt history"}
			inner := box.Draw(frame.View)
			w, h := inner.Size()
			if w <= 0 || h <= 0 {
				return
			}
			cursor := *p.composer.recall
			offset, total := cursor.Position()
			start, end := centeredWindow(total, h, total-offset)
			// Walk a copy so previewing adjacent prompts never installs them in the editor.
			cursor.Forward()
			var message authoring.Message
			for step := offset; step <= total-start; step++ {
				message, _ = cursor.Back()
			}
			rows := make([]historyEntry, end-start)
			for i := range rows {
				rows[i] = historyEntry{cursor, message}
				marker, style := "  ", p.theme.Muted
				if start+i == total-offset {
					marker, style = p.box.Glyphs.Marker+" ", p.theme.Accent
				}
				text.Of(marker+statusLineText(promptSummary(message)), style).Truncate(w, box.Glyphs.Ellipsis).Draw(inner, 0, i)
				message, _ = cursor.Forward()
			}
			shown.Stage(frame, panel{p.composer.recall, rows})
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) || p.composer.recall == nil {
				return event.Result(false)
			}
			preview, ok := event.Read(&shown)
			if i := mouse.Pos.Y - 1; ok && preview.owner == p.composer.recall && i >= 0 && i < len(preview.rows) {
				*p.composer.recall = preview.rows[i].cursor
				p.composer.recallMessage(preview.rows[i].message)
			}
			return event.Result(true)
		},
	})
}
