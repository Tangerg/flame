package terminal

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/dustin/go-humanize"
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
	return nil
}

func (a *app) attachmentDialog(resolver *attachment.Resolver, choose func(string)) modal {
	chooser := newPickerDialog(pickerDialogConfig[attachment.PathMatch]{
		stack: a.stack, title: "Attach local file", verb: always[attachment.PathMatch]("attach"),
		pickerConfig: pickerConfig[attachment.PathMatch]{
			placeholder: "search local files",
			source: func(ctx context.Context, query string, deliver func(base.Matches[attachment.PathMatch])) {
				a.tasks.lookup(ctx, func(ctx context.Context) ([]attachment.PathMatch, error) {
					return resolver.Complete(ctx, query)
				}, func(matches []attachment.PathMatch, err error) {
					deliver(base.Matches[attachment.PathMatch]{Items: matches, Err: err})
				})
			},
			label:   func(match attachment.PathMatch) string { return match.Path },
			detail:  func(match attachment.PathMatch) string { return match.Detail },
			matched: func(match attachment.PathMatch) ([]int, []int) { return match.Matched, nil },
			choose:  func(match attachment.PathMatch) { choose(match.Path) },
		},
	})
	chooser.search()
	return chooser.dialog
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
