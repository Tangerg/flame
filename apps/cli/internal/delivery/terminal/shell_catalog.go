package terminal

import (
	"context"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	shellPickerTitle                  = "Session shells"
	toggleRunningShells keymap.Action = "toggle running shells"
)

type shellCatalog struct {
	*control.PickerDialog[protocol.Shell]
	keys        keymap.Map
	shells      []protocol.Shell
	runningOnly bool
}

func (a *app) newShellPicker() *shellCatalog {
	theme := a.stack.Theme
	d := &shellCatalog{}
	d.keys.Bind(toggleRunningShells, input.Ctrl.Rune('r'))
	d.keys.Bind(stopShell, input.Alt.Rune('s'))
	d.keys.Bind(releaseShell, input.Alt.Rune('d'))
	for _, binding := range d.keys.Bindings() {
		d.keys.SetPressOnly(binding.Action, true)
	}
	d.PickerDialog = control.NewPickerDialog(control.PickerDialogConfig[protocol.Shell]{
		Stack: a.stack, Title: shellPickerTitle, Verb: control.Always[protocol.Shell]("read log"),
		PickerConfig: control.PickerConfig[protocol.Shell]{
			Placeholder: "search shells",
			Label:       func(sh protocol.Shell) string { return reading.OneLine(sh.Title) },
			Detail: func(sh protocol.Shell) string {
				status := shellStatus(sh.State, sh.ExitCode, sh.Signal)
				if sh.EndedAt == nil {
					return status
				}
				return control.JoinLabels(status, compactRelativeAge(*sh.EndedAt))
			},
			Key: func(sh protocol.Shell) string { return sh.ID },
			Indicator: func(sh protocol.Shell) text.Line {
				style := theme.Success
				switch {
				case sh.EndedAt == nil:
					style = theme.Info
				case sh.Signal != "":
					style = theme.Warning
				case sh.State == protocol.ShellLost || sh.ExitCode != nil && *sh.ExitCode != 0:
					style = theme.Danger
				}
				return text.Of(theme.Glyphs.Taken+" ", style)
			},
			Empty: func() string {
				switch {
				case len(d.shells) == 0:
					return "Reading session shells" + theme.Glyphs.Ellipsis
				case d.runningOnly && d.running() == 0:
					return "No running shells"
				}
				return ""
			},
			Preview: func(sh protocol.Shell, width int) kit.Stack {
				width -= control.PreviewInset(theme.Glyphs)
				command := text.Of(reading.OneLine(sh.Title), theme.Text)
				if command.Width() <= width/2 {
					return nil
				}
				return control.PreviewLines(command.Preview(width, control.PreviewRows, theme.Glyphs.Ellipsis), theme.Glyphs)
			},
			Choose: a.openShell,
		},
		Hints: d.hints,
		Keys:  &d.keys,
		Do: func(action keymap.Action) bool {
			if action == toggleRunningShells {
				d.runningOnly = !d.runningOnly
				d.display()
			} else {
				a.confirmShell(action)
			}
			return true
		},
	})
	return d
}

func (c *shellCatalog) hints() []control.Hint {
	hint := func(action keymap.Action, label string) control.Hint {
		return control.Hint{Key: control.FirstKey(&c.keys, action), Label: label, Action: action}
	}
	var hints []control.Hint
	if sh, selected := c.Picker.Visible(); selected {
		if shellAction(sh) == stopShell {
			hints = append(hints, hint(stopShell, "stop"))
		} else {
			hints = append(hints, hint(releaseShell, "discard"))
		}
	}
	if c.runningOnly {
		return append(hints, hint(toggleRunningShells, "show all"))
	}
	return append(hints, hint(toggleRunningShells, "running only"))
}

const noShells = "there are no shells in this session"

func (a *app) showShells() {
	if a.session.Info.ID == "" {
		a.status.Tell(noShells)
		return
	}
	d := a.shellPicker
	d.runningOnly = false
	d.Picker.Reset()
	a.reopenShells()
}

func (a *app) reopenShells() {
	d := a.shellPicker
	d.Dialog.Tell("")
	d.Dialog.Show()
	// Replacing a displayed picker invalidates its pending activation.
	// The status bar already follows this catalog while the picker is closed.
	if len(d.shells) == 0 {
		d.Picker.List().SetItems(nil)
		a.refreshShells()
		return
	}
	d.display()
}

func (c *shellCatalog) running() int {
	running := 0
	for running < len(c.shells) && c.shells[running].EndedAt == nil {
		running++
	}
	return running
}

func (c *shellCatalog) display() {
	items := c.shells
	if c.runningOnly {
		items = items[:c.running()]
	}
	c.Picker.List().SetItems(items)
}

func (a *app) refreshShells() {
	sessionID := a.session.Info.ID
	if sessionID == "" {
		return
	}
	d := a.shellPicker
	a.tasks.application(shellCatalogOperation, retry.UntilReached(func(ctx context.Context) ([]protocol.Shell, error) {
		return a.runtime.ListSessionShells(ctx, sessionID)
	}), func(shells []protocol.Shell, err error) {
		if a.session.Info.ID != sessionID {
			return
		}
		defer a.confirm.withdrawUnavailable()
		if err != nil {
			d.shells = nil
			if d.Dialog.Open() {
				d.Dialog.Dismiss()
			}
			warnFailed(a.status, "list the shells", err)
			return
		}
		slices.SortStableFunc(shells, func(x, y protocol.Shell) int {
			if (x.EndedAt == nil) == (y.EndedAt == nil) {
				if x.EndedAt == nil {
					return 0
				}
				return y.EndedAt.Compare(*x.EndedAt)
			}
			if x.EndedAt == nil {
				return -1
			}
			return 1
		})
		d.shells = shells
		a.checkRetainedLog(shells)
		if !d.Dialog.Open() {
			return
		}
		if len(shells) == 0 {
			d.Dialog.Dismiss()
			a.status.Tell(noShells)
			return
		}
		d.display()
	})
}

func shellAction(sh protocol.Shell) keymap.Action {
	if sh.EndedAt == nil {
		return stopShell
	}
	return releaseShell
}
