package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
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

func newShellView(header *sessionHeader, transcript *transcriptView, activity *activityView, prompts *queueView, status *statusView, authoredPrompt *promptView, preview func(scene.Event) scene.EventResult) *shellView {
	s := &shellView{transcript: transcript, prompt: authoredPrompt}
	// Modal focus belongs to this pane for the life of the shell. A Runtime
	// refresh can replace its contents while a dialog still has the keyboard.
	s.pane = scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{
		Key: "conversation", Focusable: func() bool { return true },
		FocusChanged: func(has bool) { s.transcript.Focus(has) },
		Preview: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			return scene.EventResult{Focus: ok && mouse.Presses(input.ButtonLeft) && event.CurrentLayout()}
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
			{Element: authoredPrompt.completion.panel.Element()},
		},
		Element: scene.ElementConfig{
			Preview: preview, Handle: func(event scene.Event) scene.EventResult {
				key, ok := event.Input().(input.Key)
				if ok {
					action, _ := authoredPrompt.focus.ActionFor(key)
					switch action {
					case base.FocusPrev:
						return event.Result(event.FocusPrev())
					case base.FocusNext:
						return event.Result(event.FocusNext())
					}
				}
				return scene.EventResult{}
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
			slots := make([]layout.Slot, len(sizes))
			for i, item := range items[:len(sizes)] {
				slots[i] = layout.Slot{Size: sizes[i], Of: item.Element}
			}
			areas := (layout.Flow{Axis: layout.Down}).Rects(space, slots)
			anchor := areas[len(areas)-1]
			return append(areas, authoredPrompt.completion.area(image.Rect(0, 0, space.X, anchor.Min.Y)))
		},
	})
	return s
}

func (s *shellView) Element() scene.Element  { return s.rows.Element() }
func (s *shellView) PromptFocused() bool     { return s.prompt.Element().FocusedWithin() }
func (s *shellView) TranscriptFocused() bool { return s.transcript.Focused() }
func (s *shellView) FocusPrompt() error      { return s.prompt.Element().RequestFocusFirst() }
func (s *shellView) FocusTranscript() error  { return s.pane.Element().RequestFocusFirst() }

func (s *shellView) SetTranscript(transcript *transcriptView) error {
	s.transcript.pane = nil
	s.transcript = transcript
	transcript.mount(s.pane)
	if s.TranscriptFocused() && transcript.selectedID() == 0 {
		return s.FocusPrompt()
	}
	return nil
}
