package terminal

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	noticeMaxRows     = 3
	noticeReadingTime = 3 * time.Second
)

// notices is where an action says what became of it. The page or the dialog
// that it was taken on shows this until the user goes on.
type notices interface {
	tell(message string)
	// warn is for an action that did not happen.
	warn(message string)
}

// wording names one action while it runs, once it is done, and for a failure to
// do it.
type wording struct{ doing, done, do string }

func warnFailed(to notices, action string, err error) {
	if errors.Is(err, base.ErrStaleSelection) {
		to.warn(selectionChanged)
		return
	}
	if open, ok := errors.AsType[*journal.Unanswered](err); ok {
		to.warn("could not confirm the request to " + action + ", repeat it to find out: " + open.Cause.Error())
		return
	}
	to.warn("could not " + action + ": " + err.Error())
}

const (
	repeatInSession   = "the session has changed, repeat the command"
	copiedToClipboard = "copied to the clipboard"
	selectionChanged  = "text changed · select again"
)

type notice struct {
	message string
	warning bool
	since   time.Time
	valid   func() bool
}

func newNotice(message string) notice { return notice{message: message, since: time.Now()} }

func newWarning(message string) notice {
	return notice{message: message, warning: true, since: time.Now()}
}

func (n notice) empty() bool { return n.message == "" }

// Keep a rejection while the user locates the typo, but do not let it
// cover a new draft or run result. Background notices are unbound.
func (n *notice) bindDraft(editor *base.Editor, at base.EditTarget) {
	if n.warning && at.Current(editor) {
		mount, revision := editor.Element().Target(), editor.Revision()
		n.valid = func() bool { return mount.Valid() && editor.Revision() == revision }
	}
}

func (n notice) current() notice {
	if n.valid != nil && !n.valid() {
		return notice{}
	}
	return n
}

// read reports whether the next key can take the notice away. It can have come
// from behind while the user was typing.
func (n notice) read() bool { return time.Since(n.since) >= noticeReadingTime }

// drawNotice ends the text where the view ends, and says so.
func drawNotice(view grid.View, said reading.Marked) {
	if _, height := view.Size(); height > 0 {
		said.MaxRows = min(said.MaxRows, height)
		said.Draw(view)
	}
}

// paragraph marks a warning. Anything else has the lead in place of the mark.
func (n notice) paragraph(theme kit.Theme, lead string, style grid.Style) reading.Marked {
	mark := text.Of(lead, style)
	if n.warning {
		mark, style = text.Of("! ", theme.Danger), theme.Text
	}
	said := reading.NewMarked(mark, statusLineText(n.message), style)
	said.MaxRows, said.Ellipsis = noticeMaxRows, theme.Glyphs.Ellipsis
	return said
}
