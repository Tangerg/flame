package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

const (
	shellHeaderMaxRows = 2
	promptPaneMinRows  = 4
	promptPaneMaxRows  = 9
)

const (
	transcriptPaneKey  = "transcript"
	promptPaneKey      = "prompt"
	shortShellHeight   = 16
	minimalShellHeight = 8
	minimalShellWidth  = 12
)

type shellDensity uint8

const (
	shellDensityNormal shellDensity = iota + 1
	shellDensityShort
	shellDensityMinimal
)

func densityForShell(width, height int) shellDensity {
	switch {
	case height < minimalShellHeight || width < minimalShellWidth:
		return shellDensityMinimal
	case height <= shortShellHeight:
		return shellDensityShort
	default:
		return shellDensityNormal
	}
}

func (d shellDensity) hidesOptionalPanes() bool {
	return d == shellDensityShort || d == shellDensityMinimal
}

func (d shellDensity) usesMinimalPrompt() bool { return d == shellDensityMinimal }

type shellView struct {
	rows       *scene.Group
	pane       *scene.Group
	transcript *transcriptView
	prompt     *promptView
}

func newShellView(header *sessionHeader, transcript *transcriptView, activity *activityView, prompts *queueView, status *statusView, authoredPrompt *promptView) *shellView {
	s := &shellView{transcript: transcript, prompt: authoredPrompt}
	// Modal focus belongs to this pane for the life of the shell. A Runtime
	// refresh can replace its contents while a dialog still has the keyboard.
	s.pane = scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{
		Key: "conversation", Focusable: func() bool { return true },
		FocusChanged: func(has bool) { s.transcript.Focus(has) },
		Preview: func(event scene.Event) scene.EventResult {
			if _, mouse := event.Input().(input.Mouse); mouse && !event.CurrentLayout() {
				return scene.EventResult{}
			}
			consumed := s.transcript.Handle(event.Input())
			mouse, pointer := event.Input().(input.Mouse)
			return scene.EventResult{Consumed: consumed, Capture: consumed && pointer && mouse.Action == input.MouseDown, Focus: consumed && pointer && mouse.Action == input.MouseDown}
		},
		Handle: func(event scene.Event) scene.EventResult {
			if mouse, ok := event.Input().(input.Mouse); ok && mouse.Action == input.MouseCancel {
				s.transcript.Handle(mouse)
			}
			return scene.EventResult{}
		},
	}})
	transcript.mount(s.pane)
	s.rows = scene.NewGroup(scene.GroupConfig{
		Axis: layout.Down,
		Items: []scene.Item{
			{Key: "header", Element: scene.NewElement(scene.Passive(header))},
			{Key: transcriptPaneKey, Element: s.pane.Element()},
			{Key: "activity", Element: scene.NewElement(scene.Passive(activity))},
			{Key: "queue", Element: scene.NewElement(scene.Passive(prompts))},
			{Key: "status", Element: scene.NewElement(scene.Passive(status))},
			{Key: promptPaneKey, Element: authoredPrompt.Element()},
		},
		Element: scene.ElementConfig{
			Preview: func(event scene.Event) scene.EventResult {
				return scene.EventResult{Consumed: s.TranscriptFocused() && s.transcript.action(event.Input()) == transcriptPrompt && s.FocusPrompt()}
			},
			Handle: func(event scene.Event) scene.EventResult {
				key, ok := event.Input().(input.Key)
				if !ok || !key.Down() || key.Code != input.Tab {
					return scene.EventResult{}
				}
				if key.Mods&input.Shift != 0 {
					return scene.EventResult{Consumed: event.FocusPrev()}
				}
				return scene.EventResult{Consumed: event.FocusNext()}
			},
		},
		Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
			density := densityForShell(space.X, space.Y)
			sizes := []layout.Sizing{layout.Measured(0, shellHeaderMaxRows), layout.Flex(1), layout.Measured(0, activityMaxRows), layout.Measured(0, queueMaxRows), layout.Fixed(1), layout.Measured(promptPaneMinRows, promptPaneMaxRows)}
			if density.hidesOptionalPanes() {
				sizes[0], sizes[2], sizes[3] = layout.Fixed(0), layout.Fixed(0), layout.Fixed(0)
			}
			if density.usesMinimalPrompt() {
				sizes[5] = layout.Fixed(1)
			}
			slots := make([]layout.Slot, len(items))
			for i, item := range items {
				slots[i] = layout.Slot{Size: sizes[i], Of: item.Element}
			}
			return (layout.Flow{Axis: layout.Down}).Rects(space, slots)
		},
	})
	return s
}

func (s *shellView) Element() scene.Element  { return s.rows.Element() }
func (s *shellView) PromptFocused() bool     { return s.prompt.Element().FocusedWithin() }
func (s *shellView) TranscriptFocused() bool { return s.transcript.Focused() }
func (s *shellView) FocusPrompt() bool       { return s.prompt.Element().RequestFocusFirst() == nil }
func (s *shellView) FocusTranscript() error  { return s.pane.Element().RequestFocusFirst() }

func (s *shellView) SetTranscript(transcript *transcriptView) {
	s.transcript.pane = nil
	s.transcript = transcript
	transcript.mount(s.pane)
	if s.TranscriptFocused() && transcript.selectedID() == 0 {
		s.FocusPrompt()
	}
}
