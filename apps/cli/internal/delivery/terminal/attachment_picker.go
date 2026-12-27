package terminal

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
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
			a.status.warn("the draft has changed, choose the file again")
			return
		}
		if !a.focusPrompt() {
			return
		}
		if err := a.composer.attachPath(path, nil, a.composer.flash); err != nil {
			a.status.warn(err.Error())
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
	var chooser *pickerDialog[namedFile]
	query := func() string { return chooser.picker.Query().Text() }
	chooser = newPickerDialog(pickerDialogConfig[namedFile]{
		stack: a.stack, title: "Attach local file", verb: always[namedFile]("attach"),
		pickerConfig: pickerConfig[namedFile]{
			placeholder: "search the files in " + folder.name(), paths: true,
			source: func(_ context.Context, query string, deliver func(base.Matches[namedFile])) {
				known := a.names.search(folder, func() { chooser.refresh() })
				if known != nil {
					deliver(base.Matches[namedFile]{Items: rankFiles(known.files, query), Err: known.err})
				}
			},
			label:   func(file namedFile) string { return file.path },
			matched: func(file namedFile) ([]int, []int) { return file.matched(query()), nil },
			empty:   func() string { return a.names.absence(query()) },
			choose:  func(file namedFile) { choose(file.path) },
		},
	})
	chooser.search()
	return chooser.dialog, nil
}

func (a *app) showAttachments() error {
	editor := a.composer.Controller()
	files := composerAttachments(editor.Elements())
	if len(files) == 0 {
		a.status.tell("the draft has no attachments")
		return nil
	}
	const showPath keymap.Action = "attachment path"
	const pathPreviewRows = 2
	var keys keymap.Map
	keys.Bind(showPath, input.Chord{Code: input.Tab})
	keys.SetPressOnly(showPath, true)
	detail := func(file composerAttachment) string {
		return file.item.MimeType + format.Separator + humanize.IBytes(uint64(file.item.Size))
	}
	theme := a.stack.theme
	var picker *pickerDialog[composerAttachment]
	picker = newPickerDialog(pickerDialogConfig[composerAttachment]{
		stack: a.stack, title: fmt.Sprintf("Attachments · %d/%d", len(files), authoring.MaxMessageAttachments),
		verb: always[composerAttachment]("detach"),
		pickerConfig: pickerConfig[composerAttachment]{
			placeholder: "search attached files",
			paths:       true,
			label:       func(file composerAttachment) string { return file.item.Name },
			detail:      detail,
			previewRows: pathPreviewRows,
			preview: func(file composerAttachment, width int) kit.Stack {
				width -= previewInset(theme.Glyphs)
				path := text.Of(text.SingleLine(file.item.Name), theme.Text)
				if path.Width()+columnGap+text.Width(detail(file)) <= width {
					return nil
				}
				return previewLines(path.Preview(width, pathPreviewRows, theme.Glyphs.Ellipsis), theme.Glyphs)
			},
			choose: func(file composerAttachment) {
				if !a.focusPrompt() {
					return
				}
				if !a.composer.Controller().RemoveElement(file.element.ID) {
					a.status.warn("the draft has changed, open the attachments again")
					return
				}
				a.flashPrompt("detached " + attachmentLabel(file.item.Name))
			},
		},
		keys: &keys,
		hints: func() []keyHint {
			if _, ok := picker.picker.List().Current(); !ok {
				return nil
			}
			return []keyHint{{key: firstKey(&keys, showPath), label: "path", action: showPath}}
		},
		do: func(keymap.Action) bool {
			if file, ok := picker.picker.List().PresentedCurrent(); ok {
				a.reader.open(nil, readerDocument{
					Title: "Attachment path", Detail: detail(file),
					Sections: []toolSection{{Style: toolSectionCode, Text: cmp.Or(file.item.Path, file.item.Name)}},
				})
			}
			return true
		},
	})
	a.inputDialog = picker.dialog
	picker.show(files)
	return nil
}
