package terminal

import (
	"cmp"
	"context"
	"image"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
)

type readerQuery struct {
	subject   string
	watch     *protocol.Topic
	read      func(context.Context) (readerDocument, error)
	follows   func(protocol.CatalogEvent) bool
	available func() bool
	// list is the one that the document is opened from, and that is there again
	// after it.
	list *control.Dialog
}

// place is where to say what became of the query. A list stays until there is a
// document to read.
func (q *readerQuery) place(page control.Notices) control.Notices {
	if q.list != nil && q.list.Open() {
		return q.list
	}
	return page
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
	notices           control.Notices
}

type readerSurfaceConfig struct {
	after        func(time.Duration, func()) func()
	catalog      CatalogChanges
	presentation blockPresentation
	stack        *control.Stack
	loop         *program.Runtime
	followShell  func(string, string)
	confirmShell func(keymap.Action)
	tasks        taskRunner
	notices      control.Notices
}

func newReaderSurface(cfg readerSurfaceConfig) *readerSurface {
	r := &readerSurface{tasks: cfg.tasks, notices: cfg.notices, followShell: cfg.followShell, documentOperation: latestSlot(), watchOperation: latestSlot(), catalog: cfg.catalog}
	r.pane = newReaderPane(cfg)
	layers := base.NewLayers(base.LayersConfig{Content: r.pane.Element})
	// Keep rendered prose, search and pointer targets in one reading column.
	// Source, diffs and logs can use the full width of the terminal.
	column := scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{
			Paint: func(frame scene.Frame) {
				frame.Fill(frame.Bounds(), grid.Style{})
			},
			Handle: func(event scene.Event) scene.EventResult {
				// The centered column leaves part of the terminal outside its
				// pointer targets.
				mouse, ok := event.Input().(input.Mouse)
				return event.Result(ok && !r.pane.find.bar.Alive() && r.pane.scroll.HandleWheel(mouse))
			},
		},
		Items: []scene.Item{{Element: layers.Element()}},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			columns := space.X
			if r.pane.prose {
				columns = readingColumns
			}
			return []image.Rectangle{control.PageColumn(space.Point, columns)}
		},
	})
	r.dialog = cfg.stack.Page(base.DialogConfig{
		Content: column.Element(), Dismissed: r.releaseDocument, CloseRequest: r.pane.leave,
	})
	r.pane.title, r.pane.close = r.dialog.Title, r.dismiss
	r.pane.front = r.dialog.Foreground
	r.pane.find = newFindBar(cfg.stack, cfg.presentation.Theme, findConfig{
		title: "Find in the reader", clipboard: r.pane.clipboard, notices: cfg.notices, reader: layers,
		target: func() (*readingSearch, *base.Transcript) {
			return &r.pane.search, r.pane.content
		},
		accept: r.pane.clearSelection,
	})
	r.tasks.watchSearch(latestSlot(), &r.pane.search, func() *base.Transcript { return r.pane.content }, nil)
	return r
}

func (r *readerSurface) show(query *readerQuery) {
	place := query.place(r.notices)
	r.tasks.announcing(place, "loading "+query.subject).session(r.documentOperation, query.read, func(document readerDocument, err error) {
		switch {
		case err != nil:
			warnFailed(place, "load "+query.subject, err)
		case query.available != nil && !query.available():
			place.Warn(query.subject + " is no longer available")
		default:
			r.open(query, document)
		}
	})
}

// forget gives up a document that is still on its way.
func (r *readerSurface) forget() { r.tasks.operations.Cancel(r.documentOperation) }

func (r *readerSurface) open(query *readerQuery, document readerDocument) {
	r.releaseDocument()
	r.notices.Tell("")
	r.shown = query
	r.replace(document, &readerPlacement{})
	if document.details != nil {
		r.enableDetails(document, *document.details)
	}
	r.pane.startAt(document.start)
	if query != nil && query.list != nil {
		query.list.Dismiss()
		r.returnTo(func() { query.list.Show() })
	}
	r.dialog.Show()
	if query == nil {
		return
	}
	if query.watch != nil {
		r.followCatalog(query)
	}
}

func (r *readerSurface) returnTo(list func()) {
	r.pane.backToList = func() {
		r.dismiss()
		list()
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
	r.dialog.SetTitle(cmp.Or(reading.OneLine(document.Title), "Entry"))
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
	r.tasks.session(r.documentOperation, retry.UntilReached(query.read), func(document readerDocument, err error) {
		switch {
		case !r.showing(query), query.available != nil && !query.available():
		case err != nil:
			r.pane.RefreshFailed("could not refresh this page: " + err.Error())
		default:
			r.replace(document, nil)
		}
	})
}

func (r *readerSurface) releaseDocument() {
	r.pane.clearCopyNotice()
	r.pane.find.dismiss()
	r.forget()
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
	r.pane.backToList = nil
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
		a.status.Tell("there is nothing to read here")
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
	session := a.session.context
	r.pane.quote = func(value string) {
		if r.dialog.Foreground() && session.current(a.session.context) {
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
					r.pane.RefreshFailed("this page is no longer kept up to date: " + err.Error())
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
