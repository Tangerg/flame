package terminal

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
)

func (a *app) attachFile(path string) error {
	if path != "" {
		return a.composer.addAttachment(path, nil)
	}
	resolver := a.composer.attachments
	if resolver == nil {
		return errors.New("attachments are unavailable in this session")
	}
	target := a.composer.Controller().Target()
	a.inputDialog = a.attachmentDialog(resolver, func(path string) {
		if !target.Current(a.composer.Controller()) {
			a.message("draft changed · choose the file again")
			return
		}
		if !a.focusPrompt() {
			return
		}
		if err := a.composer.addAttachment(path, nil); err != nil {
			a.message(err.Error())
		}
	})
	return nil
}

func (a *app) attachmentDialog(resolver *attachment.Resolver, choose func(string)) *base.Dialog {
	const title = "Attach local file"
	var chooser *pickerDialog[attachment.PathMatch]
	chooser = newPickerDialog(pickerDialogConfig[attachment.PathMatch]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs,
		title: title, search: "search local files",
		source: func(query string, deliver func(string, []attachment.PathMatch, error)) func() {
			return a.tasks.lookup(func(ctx context.Context) ([]attachment.PathMatch, error) {
				return resolver.Complete(ctx, query)
			}, func(matches []attachment.PathMatch, err error) { deliver("", matches, err) })
		},
		status: func(pending bool, err error) {
			switch {
			case pending:
				chooser.dialog.SetTitle(title + " · searching")
			case err != nil:
				chooser.dialog.SetTitle(title + " · " + statusLineText(err.Error()))
			default:
				chooser.dialog.SetTitle(title)
			}
		},
		where:  layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label:  func(match attachment.PathMatch) string { return match.Path },
		detail: func(match attachment.PathMatch) string { return match.Detail },
		choose: func(match attachment.PathMatch) { choose(match.Path) },
	})
	chooser.picker.matched = func(match attachment.PathMatch) ([]int, []int) { return match.Matched, nil }
	chooser.show(nil)
	return chooser.dialog
}

func (a *app) showAttachments() error {
	editor := a.composer.Controller()
	files := composerAttachments(editor.Elements())
	if len(files) == 0 {
		return errors.New("the composer has no attachments")
	}
	picker := newPickerDialog(pickerDialogConfig[composerAttachment]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs,
		title: "Attachments", search: "filter attached files",
		where: layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label: func(file composerAttachment) string { return file.item.Name },
		detail: func(file composerAttachment) string {
			return fmt.Sprintf("%s · %d bytes", file.item.MimeType, file.item.Size)
		},
		choose: func(file composerAttachment) {
			if !a.focusPrompt() {
				return
			}
			if !a.composer.Controller().RemoveElement(file.element.ID) {
				a.message("draft changed · reopen attachments")
				return
			}
			a.flashPrompt("detached " + file.item.Name)
		},
	})
	picker.picker.hint = "· enter detach · esc keep"
	a.inputDialog = picker.dialog
	picker.show(files)
	return nil
}
