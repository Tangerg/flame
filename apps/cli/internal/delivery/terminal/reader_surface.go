package terminal

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type readerQuery struct {
	status    string
	read      func(context.Context) (readerDocument, error)
	follows   func(changefeed.Event) bool
	available func() bool
}

func followsTopic(topics ...protocol.RuntimeTopic) func(changefeed.Event) bool {
	return func(event changefeed.Event) bool {
		return event.Affects(topics...)
	}
}

type readerSurface struct {
	pane         *readerPane
	dialog       *presentationDialog
	searchDialog *presentationDialog
	searchField  *base.Text
	shown        *readerQuery
	source       *toolBlock

	tasks   taskRunner
	status  *statusView
	message func(string)
}

type readerSurfaceConfig struct {
	theme   kit.Theme
	glyphs  kit.Glyphs
	syntax  highlight.Renderer
	stack   *workspaceScene
	loop    *program.Runtime
	tasks   taskRunner
	status  *statusView
	message func(string)
}

func newReaderSurface(cfg readerSurfaceConfig) *readerSurface {
	r := &readerSurface{tasks: cfg.tasks, status: cfg.status, message: cfg.message}
	r.pane = newReaderPane(cfg.theme, cfg.glyphs, cfg.syntax, cfg.loop.Clipboard())
	r.dialog = newPresentationDialog(cfg.stack, kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Reader",
			Content: r.pane.Element(),
		},
		Scope:  cfg.theme.Scope(),
		Glyphs: cfg.glyphs,
		Where:  layout.Placement{},
	})
	r.pane.dismiss = r.dismiss
	r.pane.openSearch = func() {
		if r.dialog.Open() {
			r.searchField.SetText("")
			r.searchDialog.Show()
		}
	}

	field := base.NewText(base.TextConfig{Label: "Find in the reader", Placeholder: findPlaceholder, Initial: "", Check: requiredText})
	r.searchField = field
	form := kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []base.Field{field},
		},
		Scope:  cfg.theme.Scope(),
		Glyphs: cfg.glyphs,
		Hints:  []keymap.Action{base.Submit, base.Cancel},
	}
	form.Behavior.Keys = base.DefaultFormKeys()
	form.Behavior.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if !r.dialog.Open() || !r.searchDialog.Open() {
			return scene.Unchanged, nil
		}
		r.searchDialog.Dismiss()
		r.pane.Find(field.Text())
		return scene.Applied, nil
	}

	dressed := kit.NewForm(form)
	r.searchDialog = newPresentationDialog(cfg.stack, kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Search reader",
			Content: formNavigation(dressed.Element(), func() { r.searchDialog.Dismiss() }),
		},
		Scope:  cfg.theme.Scope(),
		Glyphs: cfg.glyphs,
		Where:  layout.Placement{Width: compactDialogWidth, Height: findDialogHeight},
	})
	r.listenForSearch()
	return r
}

func (r *readerSurface) listenForSearch() {
	r.tasks.operations.Go(readerSearchOperation, func(ctx context.Context, lease *operationLease) {
		r.pane.search.listen(ctx, r.tasks, lease, func() *base.Transcript { return r.pane.content }, r.pane.acceptSearch)
	})
}

func (r *readerSurface) show(query *readerQuery) {
	r.load(query, query.read, func(document readerDocument) {
		r.open(query, document)
	})
}

func (r *readerSurface) load(query *readerQuery, read func(context.Context) (readerDocument, error), present func(readerDocument)) {
	r.status.note(query.status)
	r.tasks.session(readerDocumentOperation, read, func(document readerDocument, err error) {
		if query.available != nil && !query.available() {
			return
		}
		if err != nil {
			message := query.status + " failed: " + err.Error()
			if r.showing(query) {
				r.pane.RefreshFailed(message)
			}
			r.message(message)
			return
		}
		present(document)
		r.status.note(strings.ToLower(document.Title))
	})
}

func (r *readerSurface) open(query *readerQuery, document readerDocument) {
	r.releaseDocument()
	r.shown = query
	r.pane.Find("")
	r.replace(document, readerAtTop)
	r.dialog.Show()
}

func (a *app) openTranscriptReader(target readerTarget) {
	if a.transcript.Focused() && a.transcript.scroll.FollowingEnd() {
		a.transcript.revealSelected()
	}
	a.reader.open(nil, target.readerDocument())
	if tool, ok := target.(*toolBlock); ok {
		a.reader.observe(tool)
	}
}

func (r *readerSurface) observe(tool *toolBlock) {
	if r.source != nil {
		r.source.onChange = nil
	}
	r.source = tool
	tool.onChange = func() {
		r.replace(tool.readerDocument(), r.pane.refreshPlacement())
	}
}

func (r *readerSurface) restoreSource(tool *toolBlock) {
	if r.source == nil {
		return
	}
	if tool == nil {
		r.dismiss()
		return
	}
	r.observe(tool)
	r.replace(tool.readerDocument(), r.pane.refreshPlacement())
}

func (r *readerSurface) replace(document readerDocument, placement readerPlacement) {
	r.pane.replace(document, placement)
	r.dialog.Controller().SetDescription(r.pane.title)
}

func (r *readerSurface) showing(query *readerQuery) bool {
	return query != nil && r.shown == query && r.dialog.Open()
}

func (r *readerSurface) update(query *readerQuery, document readerDocument) {
	if r.showing(query) {
		r.replace(document, r.pane.refreshPlacement())
	}
}

func (r *readerSurface) follow(event changefeed.Event) {
	if r.shown != nil && r.shown.follows != nil && r.shown.follows(event) {
		r.reload()
	}
}

func (r *readerSurface) reload() {
	if r.shown == nil || r.shown.read == nil || !r.dialog.Open() {
		return
	}
	query := r.shown
	r.load(query, func(ctx context.Context) (readerDocument, error) {
		failures := 0
		for {
			document, err := query.read(ctx)
			if err == nil || !retry.IsReconnectable(err) {
				return document, err
			}
			failures++
			if err := runtimeRecoveryBackoff.Wait(ctx, failures); err != nil {
				return readerDocument{}, err
			}
		}
	}, func(document readerDocument) {
		r.update(query, document)
	})
}

func (r *readerSurface) releaseDocument() {
	r.tasks.operations.Cancel(readerDocumentOperation)
	r.shown = nil
	if r.source != nil {
		r.source.onChange = nil
		r.source = nil
	}
	r.pane.interruptSelectionGesture()
}

func (r *readerSurface) dismiss() {
	r.releaseDocument()
	r.searchDialog.Dismiss()
	r.dialog.Dismiss()
}

func (r *readerSurface) shutdown() {
	r.releaseDocument()
	r.pane.Shutdown()
}

var _ interface{ Element() scene.Element } = (*readerPane)(nil)

func (a *app) OpenReader() {
	a.transcript.ensureSelection()
	target := a.transcript.readerTargetForSelected()
	if target == nil {
		a.status.note("select a readable transcript entry")
		return
	}
	a.openTranscriptReader(target)
}
