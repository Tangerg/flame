package terminal

import (
	"cmp"
	"context"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type readerQuery struct {
	status    string
	watch     *protocol.Topic
	read      func(context.Context) (readerDocument, error)
	follows   func(protocol.CatalogEvent) bool
	available func() bool
}

func followsTopic(topics ...protocol.TopicName) func(protocol.CatalogEvent) bool {
	return func(event protocol.CatalogEvent) bool {
		return event.Affects(topics...)
	}
}

type readerMode uint8

const (
	readerRendered readerMode = iota
	readerSource
	readerOutput
)

type readerSurface struct {
	pane        *readerPane
	dialog      *base.Dialog
	shown       *readerQuery
	source      *transcriptEntry
	shell       *shellReading
	followShell func(string, string)

	tasks             taskRunner
	documentOperation operationSlot
	watchOperation    operationSlot
	catalog           CatalogChanges
	status            *statusView
	message           func(string)
}

type readerSurfaceConfig struct {
	catalog      CatalogChanges
	theme        kit.Theme
	glyphs       kit.Glyphs
	syntax       highlight.Renderer
	look         markdown.Look
	stack        *workspaceScene
	loop         *program.Runtime
	followShell  func(string, string)
	confirmShell func(keymap.Action)
	tasks        taskRunner
	status       *statusView
	message      func(string)
}

func newReaderSurface(cfg readerSurfaceConfig) *readerSurface {
	r := &readerSurface{tasks: cfg.tasks, status: cfg.status, message: cfg.message, followShell: cfg.followShell, documentOperation: latestSlot(), watchOperation: latestSlot(), catalog: cfg.catalog}
	r.pane = newReaderPane(cfg.theme, cfg.glyphs, cfg.syntax, cfg.look, cfg.loop.Clipboard())
	r.pane.confirmShell = cfg.confirmShell
	layers := base.NewLayers(base.LayersConfig{Content: r.pane.Element()})
	// Keep rendered prose, search and pointer targets in one reading column.
	// Source, diffs and logs can use the full width of the terminal.
	column := scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{
			Paint: func(frame scene.Frame) {
				frame.Fill(frame.Bounds(), grid.Style{})
			},
			Handle: func(event scene.Event) scene.EventResult {
				if r.pane.find.bar.Alive() {
					return event.Result(false)
				}
				return scrollFromMargin(event, r.pane.content)
			},
		},
		Items: []scene.Item{{Element: layers.Element()}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			var where layout.Placement
			if r.pane.prose {
				where.Width = readingColumns
			}
			return []image.Rectangle{where.In(space)}
		},
	})
	r.dialog = cfg.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Content: column.Element(), Dismissed: r.releaseDocument,
			CloseRequest: r.pane.leave,
		},
		Scope:  cfg.theme.Scope(),
		Glyphs: cfg.glyphs,
		Where:  layout.Placement{},
	})
	r.pane.close = r.dismiss
	r.pane.find = newFindBar(cfg.stack, cfg.theme, cfg.glyphs, findConfig{
		title: "Find in the reader", clipboard: r.pane.clipboard, notify: cfg.message, reader: layers,
		target: func() (*readingSearch, *base.Transcript) {
			return &r.pane.search, r.pane.content
		},
		accept: r.pane.clearSelection,
	})
	r.tasks.watchSearch(latestSlot(), &r.pane.search, func() *base.Transcript { return r.pane.content }, nil)
	return r
}

func (r *readerSurface) show(query *readerQuery) {
	r.load(query, query.read, func(document readerDocument) {
		r.open(query, document)
	})
}

func (r *readerSurface) load(query *readerQuery, read func(context.Context) (readerDocument, error), present func(readerDocument)) {
	r.status.notify(query.status)
	r.tasks.session(r.documentOperation, read, func(document readerDocument, err error) {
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
		r.status.notify("")
	})
}

func (r *readerSurface) open(query *readerQuery, document readerDocument) {
	r.releaseDocument()
	r.shown = query
	r.replace(document, &readerPlacement{})
	if document.details != nil {
		r.enableDetails(document, *document.details)
	}
	r.dialog.Show()
	if query != nil && query.watch != nil {
		r.followCatalog(query)
	}

}

func (e *transcriptEntry) watchReader(refresh func()) {
	if e.stream != nil {
		e.stream.onChange = refresh
	} else if tool, ok := e.content.(*toolBlock); ok {
		tool.onChange = refresh
	}
}

func (r *readerSurface) observe(entry *transcriptEntry) {
	if r.source != nil {
		r.source.watchReader(nil)
	}
	r.source = entry
	entry.watchReader(r.followSource)
	r.pane.metadata = entry.metadata()
}

func (r *readerSurface) followSource() {
	r.whenUnselected(r.refreshSource)
}

func (r *readerSurface) whenUnselected(refresh func()) {
	// Replacing a document retires its logical selection. Keep the displayed
	// revision until the user has finished copying or quoting it.
	if r.pane.selection.Active() {
		r.pane.resume = refresh
		return
	}
	refresh()
}

func (r *readerSurface) refreshSource() {
	r.showSource(nil)
}

func (r *readerSurface) showSource(place *readerPlacement) {
	if r.pane.mode == readerOutput {
		if r.shell == nil {
			r.followRetainedCommand()
		}
		if r.shell != nil && r.shell.output != nil {
			r.replace(*r.shell.output, place)
			return
		}
	} else if r.shell != nil && r.source == nil {
		r.replace(r.shell.details, place)
		return
	}
	target := r.source.readerTarget(r.pane.content.Layout().Width(), r.pane.mode)
	if target == nil {
		r.dismiss()
		return
	}
	r.pane.metadata = r.source.metadata()
	r.replace(target.readerDocument(), place)
}

func (r *readerSurface) restoreSource(entry *transcriptEntry) {
	if r.source == nil {
		return
	}
	if entry == nil {
		r.dismiss()
		return
	}
	r.observe(entry)
	r.followSource()
}

func (r *readerSurface) replace(document readerDocument, placement *readerPlacement) {
	r.pane.replace(document, placement)
	r.dialog.SetTitle(cmp.Or(statusLineText(document.Title), "Transcript entry"))
}

func (r *readerSurface) showing(query *readerQuery) bool {
	return query != nil && r.shown == query && r.dialog.Open()
}

func (r *readerSurface) update(query *readerQuery, document readerDocument) {
	if r.showing(query) {
		r.replace(document, nil)
	}
}

func (r *readerSurface) follow(event protocol.CatalogEvent) {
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
	r.pane.find.dismiss()
	r.tasks.operations.Cancel(r.documentOperation)
	r.tasks.operations.Cancel(r.watchOperation)
	r.shown = nil
	if r.shell != nil && r.shell.cancelDetails != nil {
		r.shell.cancelDetails()
	}
	r.shell = nil
	r.pane.mode = readerRendered
	if r.source != nil {
		r.source.watchReader(nil)
		r.source = nil
	}
	r.pane.resume = nil
	r.pane.Find("")
	r.pane.quote = nil
	r.pane.toggleSource = nil
	r.pane.backToShells = nil
	r.pane.metadata = ""
}

func (r *readerSurface) dismiss() {
	r.dialog.Dismiss()
}

func (r *readerSurface) cancel() bool {
	switch {
	case r.pane.find.bar.FocusedWithin():
		r.pane.find.dismiss()
	case r.dialog.Foreground():
		r.pane.leave()
	default:
		return false
	}
	return true
}

func (r *readerSurface) shutdown() {
	r.releaseDocument()
	r.pane.Shutdown()
}

var _ interface{ Element() scene.Element } = (*readerPane)(nil)

func (a *app) OpenReader() {
	a.openTranscriptReader(readerRendered)
}

func (a *app) openTranscriptReader(mode readerMode) {
	a.transcript.ensureSelection()
	a.readEntry(a.transcript.entries[a.transcript.selectedID()], mode)
}

func (a *app) readEntry(entry *transcriptEntry, mode readerMode) {
	alternate := readerSource
	if entry != nil {
		if tool, ok := entry.content.(*toolBlock); ok && tool.hasLog() {
			alternate = readerOutput
			// Inspecting a pending command starts on its arguments. A request
			// to follow output stays there while approval is in flight.
			if tool.running() && tool.rows[0].awaiting == "" || tool.retainedCommand() != nil {
				mode = readerOutput
			}
		} else if mode == readerOutput {
			mode = readerRendered
		}
	}
	target := entry.readerTarget(a.transcript.readerWidth(), mode)
	if target == nil {
		a.status.notify("select a readable transcript entry")
		return
	}
	selected := a.transcript.entries[a.transcript.selectedID()] == entry
	r := a.reader
	r.open(nil, target.readerDocument())
	r.pane.mode = mode
	r.observe(entry)
	if mode == readerOutput {
		r.followRetainedCommand()
	}
	if r.pane.alternate != "" {
		r.enableAlternate(alternate)
	}
	if r.pane.live || mode == readerOutput {
		r.pane.scroll.ToBottom()
	}
	if id, ordinal := a.transcript.currentMatchBlock(); selected && id != 0 && a.transcript.isSelected(id) {
		r.pane.Find(a.transcript.search.Query())
		r.pane.search.Step(r.pane.content, ordinal)
	}
	a.enableReaderQuotes()
}

func (r *readerSurface) enableDetails(shown, other readerDocument) {
	var place readerPlacement
	r.pane.toggleSource = func() {
		leaving := r.pane.placement()
		shown, other = other, shown
		r.replace(shown, &place)
		place = leaving
	}
}

func (r *readerSurface) enableAlternate(alternate readerMode) {
	separate := r.source == nil
	if !separate {
		_, separate = r.source.content.(*toolBlock)
	}
	var other readerPlacement
	r.pane.toggleSource = func() {
		if r.pane.mode == readerRendered {
			r.pane.mode = alternate
		} else {
			r.pane.mode = readerRendered
		}
		// A result, its details and its log are separate documents. Rendered
		// Markdown and its source share the same search and occurrence.
		if separate {
			place := other
			other = r.pane.placement()
			r.showSource(&place)
			if r.pane.mode == readerOutput && place.sections == nil {
				r.pane.scroll.ToBottom()
			}
			return
		}
		r.refreshSource()
		if r.pane.search.Query() != "" {
			r.pane.search.Step(r.pane.content, 0)
		}
	}
}

func (a *app) enableReaderQuotes() {
	r := a.reader
	session := a.lifecycle.state.context
	r.pane.quote = func(value string) {
		if r.dialog.Foreground() && session.current(a.lifecycle.state.context) && !a.prompts.parked() {
			r.dismiss()
			a.insertQuote(value)
		}
	}
}

func (r *readerSurface) followCatalog(query *readerQuery) {
	r.tasks.operations.GoSession(r.watchOperation, func(ctx context.Context, lease *operationLease) {
		refresh := func(err error) error {
			return r.tasks.deliver(ctx, func() {
				if !r.tasks.operations.Current(lease) || !r.showing(query) {
					return
				}
				if err != nil {
					r.pane.RefreshFailed("watch failed: " + err.Error())
					return
				}
				r.reload()
			})
		}
		monitor := runtimeChangeMonitor{source: r.catalog, topics: []protocol.Topic{*query.watch}, recovery: runtimeRecoveryBackoff, applyEvent: func(protocol.CatalogEvent) error { return refresh(nil) }}
		if err := monitor.run(ctx); err != nil && ctx.Err() == nil {
			_ = refresh(err)
		}
	})
}
