package bridge

import (
	"errors"
	"math"
)

type PreviewBounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

//flame:enum
type PreviewCommand string

const (
	Navigate   PreviewCommand = "navigate"
	Back       PreviewCommand = "back"
	Forward    PreviewCommand = "forward"
	Reload     PreviewCommand = "reload"
	Stop       PreviewCommand = "stop"
	Selection  PreviewCommand = "selection"
	Screenshot PreviewCommand = "screenshot"
	Find       PreviewCommand = "find"
	Close      PreviewCommand = "close"
)

//flame:event PreviewUpdate
const PreviewChangedEvent = "desktop:preview-changed"

type PreviewUpdate struct {
	ID           string `json:"id"`
	URL          string `json:"url"`
	Title        string `json:"title"`
	Loading      bool   `json:"loading"`
	Back         bool   `json:"back"`
	Forward      bool   `json:"forward"`
	Error        string `json:"error,omitempty"`
	Selection    string `json:"selection,omitempty"`
	Screenshot   string `json:"screenshot,omitempty"`
	Found        bool   `json:"found,omitempty"`
	FocusAddress bool   `json:"focusAddress,omitempty"`
}

func ValidatePreviewBounds(bounds PreviewBounds) error {
	if math.IsInf(bounds.X, 0) || math.IsNaN(bounds.X) || math.IsInf(bounds.Y, 0) || math.IsNaN(bounds.Y) {
		return errors.New("desktop host: non-finite preview coordinates")
	}
	return validate(bounds)
}
