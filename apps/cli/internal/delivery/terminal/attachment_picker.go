package terminal

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/dustin/go-humanize"
)

func (a *app) attachFile(argument string, accept func()) error {
	if path := strings.TrimLeftFunc(argument, unicode.IsSpace); path != "" {
		return a.composer.attachPath(path, accept, a.composer.flash)
	}
	accept()
	target := a.composer.Controller().Target()
	dialog, err := a.attachmentDialog(a.composer.local, func(path string) {
		if !target.Current(a.composer.Controller()) {
			a.status.Warn("the draft has changed, choose the file again")
			return
		}
		if !a.focusPrompt() {
			return
		}
		if err := a.composer.attachPath(path, nil, a.composer.flash); err != nil {
			a.status.Warn(err.Error())
		}
	})
	if err != nil {
		return err
	}
	a.inputDialog = dialog
	return nil
}

func (a *app) attachmentDialog(local *localFiles, choose func(string)) (modal, error) {
	folder, err := local.folder()
	if err != nil {
		return nil, err
	}
	var chooser *control.PickerDialog[namedFile]
	query := func() string { return chooser.Picker.Query().Text() }
	chooser = control.NewPickerDialog(control.PickerDialogConfig[namedFile]{
		Stack: a.stack, Title: "Attach local file", Verb: control.Always[namedFile]("attach"),
		PickerConfig: control.PickerConfig[namedFile]{
			Placeholder: "search the files in " + folder.name(), Paths: true,
			Source: func(_ context.Context, query string, deliver func(base.Matches[namedFile])) {
				known := a.names.search(folder, func() { chooser.Refresh() })
				if known != nil {
					deliver(base.Matches[namedFile]{Items: rankFiles(known.files, query), Err: known.err})
				}
			},
			Label:   func(file namedFile) string { return file.path },
			Matched: func(file namedFile) ([]int, []int) { return file.matched(query()), nil },
			Empty:   func() string { return a.names.absence(query()) },
			Choose:  func(file namedFile) { choose(file.path) },
		},
	})
	chooser.Search()
	return chooser.Dialog, nil
}

func (a *app) showAttachments() error {
	editor := a.composer.Controller()
	files := composerAttachments(editor.Elements())
	if len(files) == 0 {
		a.status.Tell("the draft has no attachments")
		return nil
	}
	const showPath keymap.Action = "attachment path"
	const pathPreviewRows = 2
	var keys keymap.Map
	keys.Bind(showPath, input.Chord{Code: input.Tab})
	keys.SetPressOnly(showPath, true)
	detail := func(file composerAttachment) string {
		return file.item.MIMEType + format.Separator + humanize.IBytes(uint64(file.item.Size))
	}
	theme := a.stack.Theme
	var picker *control.PickerDialog[composerAttachment]
	picker = control.NewPickerDialog(control.PickerDialogConfig[composerAttachment]{
		Stack: a.stack, Title: fmt.Sprintf("Attachments · %d", len(files)),
		Verb: control.Always[composerAttachment]("detach"),
		PickerConfig: control.PickerConfig[composerAttachment]{
			Placeholder: "search attached files",
			Paths:       true,
			Label:       func(file composerAttachment) string { return file.item.Name },
			Detail:      detail,
			PreviewRows: pathPreviewRows,
			Preview: func(file composerAttachment, width int) kit.Stack {
				width -= control.PreviewInset(theme.Glyphs)
				path := text.Of(text.SingleLine(file.item.Name), theme.Text)
				if path.Width()+control.ColumnGap+text.Width(detail(file)) <= width {
					return nil
				}
				return control.PreviewLines(path.Preview(width, pathPreviewRows, theme.Glyphs.Ellipsis), theme.Glyphs)
			},
			Choose: func(file composerAttachment) {
				if !a.focusPrompt() {
					return
				}
				if !a.composer.Controller().RemoveElement(file.element.ID) {
					a.status.Warn("the draft has changed, open the attachments again")
					return
				}
				a.flashPrompt("detached " + attachmentLabel(file.item.Name))
			},
		},
		Keys: &keys,
		Hints: func() []control.Hint {
			if _, ok := picker.Picker.Visible(); !ok {
				return nil
			}
			return []control.Hint{{Key: control.FirstKey(&keys, showPath), Label: "path", Action: showPath}}
		},
		Do: func(keymap.Action) bool {
			if file, ok := picker.Picker.List().PresentedCurrent(); ok {
				a.reader.open(nil, readerDocument{
					Title: "Attachment path", Detail: detail(file),
					Sections: []toolSection{{Style: toolSectionCode, Text: cmp.Or(file.item.Path, file.item.Name)}},
				})
			}
			return true
		},
	})
	a.inputDialog = picker.Dialog
	picker.Show(files)
	return nil
}
