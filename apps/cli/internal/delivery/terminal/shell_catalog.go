package terminal

import (
	"context"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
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
	*pickerDialog[protocol.Shell]
	keys        keymap.Map
	shells      []protocol.Shell
	runningOnly bool
}

func (a *app) newShellPicker() *shellCatalog {
	theme := a.stack.theme
	d := &shellCatalog{}
	d.keys.Bind(toggleRunningShells, input.Ctrl.Rune('r'))
	d.keys.Bind(stopShell, input.Alt.Rune('s'))
	d.keys.Bind(releaseShell, input.Alt.Rune('d'))
	for _, binding := range d.keys.Bindings() {
		d.keys.SetPressOnly(binding.Action, true)
	}
	d.pickerDialog = newPickerDialog(pickerDialogConfig[protocol.Shell]{
		stack: a.stack, title: shellPickerTitle, verb: always[protocol.Shell]("read log"),
		pickerConfig: pickerConfig[protocol.Shell]{
			placeholder: "search shells",
			label:       func(sh protocol.Shell) string { return statusLineText(sh.Title) },
			detail: func(sh protocol.Shell) string {
				status := shellStatus(sh.State, sh.ExitCode, sh.Signal)
				if sh.EndedAt == nil {
					return status
				}
				return joinStatusLabels(status, compactRelativeAge(*sh.EndedAt))
			},
			key: func(sh protocol.Shell) string { return sh.ID },
			indicator: func(sh protocol.Shell) text.Line {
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
			empty: func() string {
				switch {
				case len(d.shells) == 0:
					return "Reading session shells" + theme.Glyphs.Ellipsis
				case d.runningOnly && d.running() == 0:
					return "No running shells"
				}
				return ""
			},
			preview: func(sh protocol.Shell, width int) kit.Stack {
				width -= previewInset(theme.Glyphs)
				command := text.Of(statusLineText(sh.Title), theme.Text)
				if command.Width() <= width/2 {
					return nil
				}
				return previewLines(command.Preview(width, defaultPreviewRows, theme.Glyphs.Ellipsis), theme.Glyphs)
			},
			choose: a.openShell,
		},
		hints: d.hints,
		keys:  &d.keys,
		do: func(action keymap.Action) bool {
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

func (d *shellCatalog) hints() []keyHint {
	hint := func(action keymap.Action, label string) keyHint {
		return keyHint{key: firstKey(&d.keys, action), label: label, action: action}
	}
	var hints []keyHint
	if sh, selected := d.picker.List().Current(); selected {
		if shellAction(sh) == stopShell {
			hints = append(hints, hint(stopShell, "stop"))
		} else {
			hints = append(hints, hint(releaseShell, "discard"))
		}
	}
	if d.runningOnly {
		return append(hints, hint(toggleRunningShells, "show all"))
	}
	return append(hints, hint(toggleRunningShells, "running only"))
}

const noShells = "there are no shells in this session"

func (a *app) showShells() {
	if a.lifecycle.state.current.ID == "" {
		a.status.tell(noShells)
		return
	}
	d := a.shellPicker
	d.runningOnly = false
	d.picker.Reset()
	a.reopenShells()
}

func (a *app) reopenShells() {
	d := a.shellPicker
	d.dialog.tell("")
	d.dialog.Show()
	// Replacing a displayed picker invalidates its pending activation.
	// The status bar already follows this catalog while the picker is closed.
	if len(d.shells) == 0 {
		d.picker.List().SetItems(nil)
		a.refreshShells()
		return
	}
	d.display()
}

func (d *shellCatalog) running() int {
	running := 0
	for running < len(d.shells) && d.shells[running].EndedAt == nil {
		running++
	}
	return running
}

func (d *shellCatalog) display() {
	items := d.shells
	if d.runningOnly {
		items = items[:d.running()]
	}
	d.picker.List().SetItems(items)
}

func (a *app) refreshShells() {
	sessionID := a.lifecycle.state.current.ID
	if sessionID == "" {
		return
	}
	d := a.shellPicker
	a.tasks.application(shellCatalogOperation, retry.UntilReached(func(ctx context.Context) ([]protocol.Shell, error) {
		return a.runtime.ListSessionShells(ctx, sessionID)
	}), func(shells []protocol.Shell, err error) {
		if a.lifecycle.state.current.ID != sessionID {
			return
		}
		defer a.confirm.withdrawUnavailable()
		if err != nil {
			d.shells = nil
			if d.dialog.Open() {
				d.dialog.Dismiss()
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
		if !d.dialog.Open() {
			return
		}
		if len(shells) == 0 {
			d.dialog.Dismiss()
			a.status.tell(noShells)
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
