package terminal

import (
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/base"
)

// wording names one action while it runs, once it is done, and for a failure to
// do it.
type wording struct{ doing, done, do string }

func warnFailed(to control.Notices, action string, err error) {
	if errors.Is(err, base.ErrStaleSelection) {
		to.Warn(selectionChanged)
		return
	}
	if open, ok := errors.AsType[*journal.Unanswered](err); ok {
		to.Warn("could not confirm the request to " + action + ", repeat it to find out: " + open.Cause.Error())
		return
	}
	to.Warn("could not " + action + ": " + err.Error())
}

const (
	repeatInSession   = "the session has changed, repeat the command"
	copiedToClipboard = "copied to the clipboard"
	selectionChanged  = "text changed · select again"
)
