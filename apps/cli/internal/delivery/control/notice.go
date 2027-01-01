package control

import (
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	NoticeRows = 3
	NoticeTime = 3 * time.Second
)

// Notices is where an action says what became of it. The page or the dialog
// that it was taken on shows this until the user goes on.
type Notices interface {
	Tell(message string)
	// Warn is for an action that did not happen.
	Warn(message string)
}

type Notice struct {
	message string
	Warning bool
	since   time.Time
	Valid   func() bool
}

func NewNotice(message string) Notice { return Notice{message: message, since: time.Now()} }

func NewWarning(message string) Notice {
	return Notice{message: message, Warning: true, since: time.Now()}
}

func (n Notice) Empty() bool { return n.message == "" }

// Keep a rejection while the user locates the typo, but do not let it
// cover a new draft or run result. Background notices are unbound.
func (n *Notice) BindDraft(editor *base.Editor, at base.EditTarget) {
	if n.Warning && at.Current(editor) {
		mount, revision := editor.Element().Target(), editor.Revision()
		n.Valid = func() bool { return mount.Valid() && editor.Revision() == revision }
	}
}

func (n Notice) Current() Notice {
	if n.Valid != nil && !n.Valid() {
		return Notice{}
	}
	return n
}

// Read reports whether the next key can take the notice away. It can have come
// from behind while the user was typing.
func (n Notice) Read() bool { return time.Since(n.since) >= NoticeTime }

// DrawNotice ends the text where the view ends, and says so.
func DrawNotice(view grid.View, said reading.Marked) {
	if _, height := view.Size(); height > 0 {
		said.MaxRows = min(said.MaxRows, height)
		said.Draw(view)
	}
}

// Paragraph marks a warning. Anything else has the lead in place of the mark.
func (n Notice) Paragraph(theme kit.Theme, lead string, style grid.Style) reading.Marked {
	mark := text.Of(lead, style)
	if n.Warning {
		mark, style = text.Of("! ", theme.Danger), theme.Text
	}
	said := reading.NewMarked(mark, reading.OneLine(n.message), style)
	said.MaxRows, said.Ellipsis = NoticeRows, theme.Glyphs.Ellipsis
	return said
}
