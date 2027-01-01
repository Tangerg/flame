package control

import (
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

func FitLabel(room int, options ...string) string {
	for _, label := range options {
		if text.Width(label) <= room {
			return label
		}
	}
	return ""
}

type Target struct {
	Action keymap.Action
	Area   image.Rectangle
}

func ActionAt(controls []Target, pos image.Point) keymap.Action {
	for _, control := range controls {
		if pos.In(control.Area) {
			return control.Action
		}
	}
	return ""
}

func FirstKey(keys *keymap.Map, action keymap.Action, earlier ...*keymap.Map) string {
	if bindings := keys.KeysAfter(action, earlier...); len(bindings) > 0 {
		return bindings[0].String()
	}
	return ""
}

// QuietFrame lets a frame with the keyboard focus only come forward a little.
// The accent color is for a decision that is waiting, and the caret already
// shows where typing goes.
func QuietFrame(theme kit.Theme) kit.Theme {
	theme.Accent = theme.Border
	theme.Accent.FG = theme.Border.FG.Blend(theme.Muted.FG, 0.4)
	return theme
}

// Hint names what a key does next. One with an action also answers a click.
type Hint struct {
	Key, Label string
	Action     keymap.Action
	Awaits     bool
	Optional   bool     // Show only if space remains after the current actions.
	Captions   []string // Expand a guide key after fitting the actions on its left.
}

func OptionalHint(key, label string, action keymap.Action) Hint {
	if key == "" {
		return Hint{}
	}
	return Hint{Key: key, Label: label, Action: action, Optional: true}
}

// Line puts the key ahead of its label and both behind the text around them.
func (h Hint) Line(theme kit.Theme) text.Line {
	if h.Awaits {
		return text.Of(strings.TrimSpace(h.Key+" "+h.Label), theme.Accent)
	}
	if h.Key == "" {
		return text.Of(h.Label, theme.Muted)
	}
	key := theme.Muted
	if !h.Optional {
		key.Attr |= grid.Bold
	}
	if h.Label == "" {
		return text.Of(h.Key, key)
	}
	return append(text.Of(h.Key, key), text.Of(" "+h.Label, theme.Subtle)...)
}

// HintGap sets facts and keys on one row apart without a divider.
const HintGap = 4

func (h Hint) Draw(view grid.View, theme kit.Theme, x int, controls *[]Target) int {
	used := h.Line(theme).Draw(view, x, 0)
	if h.Action != "" {
		*controls = append(*controls, Target{Action: h.Action, Area: grid.Area(x, 0, used, 1)})
	}
	return used
}

// Leave room for the way back after the primary action. Other keys fill the
// row in order, including when remapped. A guide without a key is a note.
func DrawHints(view grid.View, theme kit.Theme, hints []Hint, guide Hint, gap int) []Target {
	width, height := view.Size()
	if height == 0 {
		return nil
	}
	left, right := 0, width
	var controls []Target
	hints = slices.DeleteFunc(hints, func(hint Hint) bool { return hint.Key == "" || text.Width(hint.Key) > width })
	guideX := width - guide.Line(theme).Width()
	guideGap := gap
	switch {
	case len(hints) == 0:
		guideGap = 0
	case !guide.Optional && guideX < width:
		// Preserve the primary action. A guide may come closer than two adjacent actions.
		if space := guideX - hints[0].Line(theme).Width(); space > 0 {
			guideGap = min(gap, HintGap/2, space)
			right = guideX - guideGap
		}
	}
	for i, hint := range hints {
		x := left
		if i == 0 {
			if hint.Line(theme).Width() > width {
				hint.Label = ""
			}
		} else {
			x += gap
			if x+hint.Line(theme).Width() > right {
				continue
			}
		}
		left = x + hint.Draw(view, theme, x, &controls)
	}
	if left+guideGap <= guideX && guideX < width {
		if len(guide.Captions) > 0 {
			guide.Label = FitLabel(guideX-left-guideGap-1, guide.Captions...)
			guideX = width - guide.Line(theme).Width()
		}
		guide.Draw(view, theme, guideX, &controls)
	}
	return controls
}

// HintRow shows what the keys of a layer do next. A click on a hint with an
// action runs it. The last hint can reserve space for the way back.
func (stack *Stack) HintRow(front func() bool, hints func(int) ([]Hint, Hint), act func(keymap.Action)) scene.ElementConfig {
	var shown scene.Snapshot[[]Target]
	return scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			if stack.DrawRepeat(frame.View, front()) {
				shown.Stage(frame, nil)
				return
			}
			keys, last := hints(frame.Bounds().Dx())
			shown.Stage(frame, DrawHints(frame.View, stack.Theme, keys, last, HintGap))
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			action, _ := event.Read(&shown, func(controls []Target) keymap.Action {
				return ActionAt(controls, mouse.Pos)
			})
			if action == "" {
				return event.Result(false)
			}
			act(action)
			return event.Result(true)
		},
	}
}
