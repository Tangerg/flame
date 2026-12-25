package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/dustin/go-humanize"
)

func (a *app) attachFile(path string) error {
	if path != "" {
		return a.composer.addAttachment(path, nil)
	}
	target := a.composer.Controller().Target()
	dialog, err := a.attachmentDialog(a.composer.local, func(path string) {
		if !target.Current(a.composer.Controller()) {
			a.status.warn("the draft has changed, choose the file again")
			return
		}
		if !a.focusPrompt() {
			return
		}
		if err := a.composer.addAttachment(path, nil); err != nil {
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
	picker := newPickerDialog(pickerDialogConfig[composerAttachment]{
		stack: a.stack, title: "Attachments", verb: always[composerAttachment]("detach"),
		pickerConfig: pickerConfig[composerAttachment]{
			placeholder: "search attached files",
			label:       func(file composerAttachment) string { return file.item.Name },
			detail: func(file composerAttachment) string {
				return file.item.MimeType + format.Separator + humanize.IBytes(uint64(file.item.Size))
			},
			choose: func(file composerAttachment) {
				if !a.focusPrompt() {
					return
				}
				if !a.composer.Controller().RemoveElement(file.element.ID) {
					a.status.warn("the draft has changed, open the attachments again")
					return
				}
				a.flashPrompt("detached " + file.item.Name)
			},
		},
	})
	a.inputDialog = picker.dialog
	picker.show(files)
	return nil
}
