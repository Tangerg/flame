package terminal

import (
	"context"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const sessionDelete keymap.Action = "delete-session"

const (
	// Enough rows to separate the counts, the list, the input and its hints.
	spacedDashboardRows = 26
	// Enough rows to separate a session's facts, prompt and reply.
	spacedPreviewRows = 12
)

type sessionCenterPane struct {
	keys           keymap.Map
	dismiss        func()
	group          *scene.Group
	theme          kit.Theme
	picker         *picker[conversation.Session]
	catalog        sessionCatalog
	preview        *sessionPreview
	previewFailure string
	dashboard      *agentDashboard
	refreshing     bool
	rowsChanged    func()
	loadMore       func()
	toggleFavorite func(conversation.Session)
	rename         func(conversation.Session)
	delete         func(conversation.Session)
}

func newSessionCenterPane(theme kit.Theme, dashboard *agentDashboard, open func(conversation.Session)) *sessionCenterPane {
	center := &sessionCenterPane{theme: theme, dashboard: dashboard}
	center.keys.Bind(agentFavorite, input.Alt.Rune('f'))
	center.keys.Bind(agentRename, input.Alt.Rune('r'))
	center.keys.Bind(sessionDelete, input.Alt.Rune('d'))
	if dashboard == nil {
		center.keys.Bind(agentMore, input.Alt.Rune('l'))
	}
	for _, binding := range center.keys.Bindings() {
		center.keys.SetPressOnly(binding.Action, true)
	}
	config := pickerConfig[conversation.Session]{
		placeholder: "search, or s:running w:path id:…",
		label: func(session conversation.Session) string {
			if dashboard != nil {
				return dashboard.label(session)
			}
			return markFavorite(session, displayTitle(session))
		},
		detail: func(session conversation.Session) string {
			age := compactRelativeAge(session.UpdatedAt)
			if dashboard != nil && !dashboard.byWorkspace && center.spansWorkspaces() {
				return workspaceName(displayWorkspace(session.Workspace)) + format.Separator + age
			}
			if dashboard == nil {
				return joinStatusLabels(notableState(session), age)
			}
			return age
		},
		key:    func(session conversation.Session) string { return session.ID },
		choose: open,
		source: func(_ context.Context, query string, deliver func(base.Matches[conversation.Session])) {
			rows, pattern := center.matches(query)
			deliver(base.Matches[conversation.Session]{Items: rows, Pattern: pattern})
		},
	}
	center.picker = newPicker(theme, config)
	center.picker.total = func() int { return len(center.catalog.items) }
	center.picker.hint = "loaded sessions"
	center.picker.align = layout.Start
	center.picker.indicator = center.agentIndicator
	center.picker.List().Subscribe(func() {
		if !center.refreshing {
			center.rowsChanged()
		}
	})
	return center
}

// The preview spells the mark out. A word here would push the titles apart.
func markFavorite(session conversation.Session, title string) string {
	if session.Favorite {
		return "* " + title
	}
	return title
}

func (s *sessionCenterPane) spansWorkspaces() bool {
	return slices.ContainsFunc(s.catalog.items, func(session conversation.Session) bool {
		return session.Workspace.Path != s.catalog.items[0].Workspace.Path
	})
}

func (s *sessionCenterPane) title() string {
	if s.dashboard != nil {
		return "Agent Dashboard"
	}
	return "Sessions"
}

func (s *sessionCenterPane) replaceCatalogRows(catalog sessionCatalog) bool {
	s.catalog = catalog
	rows, _ := s.matches(s.picker.Query().Text())
	// A write and its event can deliver the same rows in consecutive reads.
	// Replacing them would revoke the presented selection until the next frame.
	if slices.EqualFunc(rows, s.picker.List().Items(), conversation.Session.Equal) {
		s.Element().Invalidate()
		return false
	}
	s.refreshRows()
	return true
}

// A refreshed picker starts at its first row. The session and the view that were
// there return before anyone hears of it, because a reply in progress belongs to
// the highlighted session.
func (s *sessionCenterPane) refreshRows() {
	list := s.picker.List()
	selected, _ := list.Current()
	row, offset := list.Selected(), list.Scroll().Offset()
	s.refreshing = true
	s.picker.Refresh()
	next := row
	for i := range list.Shown() {
		if session, _ := list.At(i); session.ID == selected.ID {
			next = i
			break
		}
	}
	list.Scroll().By(offset)
	list.Select(next)
	if next == row {
		// The user may have scrolled away from the highlighted session.
		list.Scroll().By(offset - list.Scroll().Offset())
	}
	s.refreshing = false
	s.rowsChanged()
}

type sessionFilter struct {
	key, value string
}

func (s *sessionCenterPane) matches(query string) ([]conversation.Session, string) {
	var pattern []string
	var filters []sessionFilter
	for word := range strings.FieldsSeq(query) {
		key, value, found := strings.Cut(strings.ToLower(word), ":")
		if found {
			switch key {
			case "a", "s", "w", "id", "m":
				filters = append(filters, sessionFilter{key, value})
				continue
			}
		}
		if len(filters) == 0 {
			pattern = append(pattern, word)
		} else {
			last := &filters[len(filters)-1]
			last.value = strings.TrimSpace(last.value + " " + strings.ToLower(word))
		}
	}
	rows := slices.Clone(s.catalog.items)
	for _, filter := range filters {
		rows = slices.DeleteFunc(rows, func(session conversation.Session) bool {
			return !s.matchesFilter(session, filter)
		})
	}
	if s.dashboard != nil {
		s.dashboard.sortSessions(rows)
	}
	return rows, strings.Join(pattern, " ")
}

func (s *sessionCenterPane) matchesFilter(session conversation.Session, filter sessionFilter) bool {
	contains := func(value string) bool { return strings.Contains(strings.ToLower(value), filter.value) }
	switch filter.key {
	case "a":
		if s.dashboard != nil {
			return contains(s.dashboard.title(session)) || contains(s.dashboard.openingLabels[session.ID])
		}
		return contains(session.Title)
	case "s":
		return strings.HasPrefix(strings.ToLower(agentState(session)), filter.value) || strings.HasPrefix(string(session.Status), filter.value) ||
			session.Favorite && strings.HasPrefix("favorite", filter.value)
	case "w":
		return contains(displayWorkspace(session.Workspace))
	case "id":
		return contains(session.ID)
	case "m":
		return contains(session.Provider + "/" + session.Model)
	}
	return false
}

func (s *sessionCenterPane) Element() scene.Element {
	if s.group == nil {
		header := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			if s.dashboard != nil {
				s.drawDashboardHeader(frame.View)
			}
		}})
		preview := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { s.drawPreview(frame.View) }})
		help := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			if !s.Element().FocusedWithin() {
				return
			}
			if s.dashboard != nil {
				s.drawDashboardHelp(frame.View)
				return
			}
			hints := []string{"enter open", firstKey(&s.keys, agentFavorite) + " favorite", firstKey(&s.keys, agentRename) + " rename", firstKey(&s.keys, sessionDelete) + " delete"}
			if s.catalog.traversal.Cursor() != "" {
				hints = append(hints, firstKey(&s.keys, agentMore)+" load more")
			}
			kit.Label{Text: strings.Join(hints, format.Separator), Style: s.theme.Subtle, Ellipsis: s.theme.Glyphs.Ellipsis}.Draw(frame.View)
		}})
		items := []scene.Item{{Element: header}, {Element: s.picker.Element()}, {Element: preview}, {Element: help}}
		if s.dashboard != nil {
			items = append(items, scene.Item{Element: s.agentInput()}, scene.Item{Element: s.dashboard.completion.panel.Element()})
		}
		s.group = scene.NewGroup(scene.GroupConfig{
			Items:   items,
			Layout:  s.layout,
			Element: scene.ElementConfig{Shortcut: s.handleKey},
		})
	}
	return s.group.Element()
}

func (s *sessionCenterPane) layout(space scene.Space, _ []scene.Item) []image.Rectangle {
	w, h := space.X, space.Y
	header, help, panel := 0, min(1, max(0, h-3)), 0
	preview := min(9, max(0, (h-help-1)/2))
	if d := s.dashboard; d != nil {
		if h >= 8 {
			header = 1
		}
		if h >= spacedDashboardRows {
			header, help = 2, 2
		}
		overhead := s.inputBox().Overhead()
		panel = min(overhead.Y+d.editor.HeightForWidth(max(0, w-overhead.X)), max(1, h-header-help-3), h)
		preview = min(10, max(0, (h-header-help-panel-1)/2))
	}
	available := max(0, h-header-help-panel)
	areas := []image.Rectangle{
		grid.Area(0, 0, w, header), grid.Area(0, header, w, available-preview),
		grid.Area(0, header+available-preview, w, preview), grid.Area(0, h-help, w, help),
	}
	if s.dashboard != nil && s.dashboard.help && w < 96 {
		areas[1] = grid.Area(0, header, w, min(1, available))
		areas[2] = grid.Area(0, header+1, w, max(0, available-1))
	} else if available >= 5 && (w >= 96 || s.dashboard == nil && w >= 90) {
		split := w * 9 / 20
		areas[1] = grid.Area(0, header, split, available)
		areas[2] = grid.Area(split+2, header, w-split-2, available)
	}
	if s.dashboard != nil {
		areas = append(areas, grid.Area(0, h-help-panel, w, panel), s.dashboard.completion.area(grid.Area(0, header, w, available)))
	}
	return areas
}

func (b *sessionBrowser) refreshPreview() {
	if b.dialog == nil || !b.dialog.Open() {
		return
	}
	pane := b.pane
	selected, ok := pane.picker.List().Current()
	if pane.dashboard != nil {
		pane.selectAgent(selected)
	} else {
		pane.preview, pane.previewFailure = nil, ""
	}
	if !ok {
		b.tasks.operations.Cancel(sessionPreviewOperation)
		return
	}
	b.loadPreview(selected.ID)
}

func (b *sessionBrowser) loadPreview(sessionID string) {
	pane := b.pane
	b.tasks.application(sessionPreviewOperation, func(ctx context.Context) (conversation.SessionSnapshot, error) {
		return b.runtime.GetSession(ctx, sessionID)
	}, func(snapshot conversation.SessionSnapshot, err error) {
		if d := pane.dashboard; d != nil {
			d.activeRunID = ""
			d.waiting = nil
			if err == nil {
				if run, ok := snapshot.ActiveRun(); ok {
					d.activeRunID = run.ID
					d.waiting = snapshot.Interrupts
					d.waitingRuns.ReplaceRuns(snapshot.Runs)
				}
			}
		}
		pane.previewFailure = ""
		if err == nil {
			pane.preview, err = previewSession(snapshot, b.presentation())
		}
		if err != nil {
			pane.preview, pane.previewFailure = nil, "Preview unavailable · "+statusLineText(err.Error())
		}
		pane.Element().Invalidate()
	})
}

func (s *sessionCenterPane) drawPreview(view grid.View) {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	if s.dashboard != nil && s.dashboard.help {
		s.drawDashboardGuide(view)
		return
	}
	session, ok := s.picker.List().Current()
	if !ok {
		view.Text(0, 1, "No loaded sessions", s.theme.Muted)
		return
	}
	title := displayTitle(session)
	if d := s.dashboard; d != nil {
		title = d.title(session)
		if d.currentID == session.ID {
			title += " · current session"
		}
	}
	line := func(value string, style grid.Style) kit.Split {
		return kit.Split{Start: text.Of(value, style), Ellipsis: s.theme.Glyphs.Ellipsis}
	}
	// Below the list, its selected row already shows the whole title.
	gap, heading := kit.Gap(0), grid.Drawable(kit.Gap(1))
	if height >= spacedPreviewRows {
		gap, heading = 1, line(statusLineText(title), s.theme.Strong)
	}
	rows := kit.Stack{heading}
	stats := joinStatusLabels(agentState(session), session.Model)
	if session.Favorite {
		stats = joinStatusLabels("favorite", stats)
	}
	if s.preview != nil {
		stats = joinStatusLabels(stats, s.preview.stats)
	}
	rows = append(rows, line(fitWorkspace(session.Workspace, width, s.theme.Glyphs.Ellipsis), s.theme.Subtle), line(stats, s.theme.Subtle))
	switch {
	case s.previewFailure != "":
		rows = append(rows, gap, line(s.previewFailure, s.theme.Warning))
	case s.preview == nil:
		rows = append(rows, gap, line("Loading activity…", s.theme.Muted))
	default:
		if len(s.preview.attention) > 0 {
			rows = append(rows, gap)
		}
		for _, notice := range s.preview.attention {
			rows = append(rows, kit.Split{Start: notice, Ellipsis: s.theme.Glyphs.Ellipsis})
		}
		if s.preview.prompt != nil {
			rows = append(rows, gap, s.preview.prompt)
		}
		if len(s.preview.activity) > 0 {
			rows = append(append(rows, gap), s.preview.activity...)
		}
	}
	rows.Draw(view)
}

// A key reaches the pane before its search field and list read it.
func (s *sessionCenterPane) handleKey(event scene.Event) scene.EventResult {
	key, ok := event.Input().(input.Key)
	if !ok || !key.Down() {
		return event.Result(false)
	}
	if s.dashboard != nil {
		if s.handleDashboardKey(key) {
			return event.Result(true)
		}
		if s.dashboard.editor.Element().FocusedWithin() {
			return event.Result(false)
		}
	}
	_, handled := runBound(&s.keys, key, func(action keymap.Action) bool {
		if action == agentMore {
			if s.loadMore != nil {
				s.loadMore()
			}
			return true
		}
		session, visible := s.picker.List().PresentedCurrent()
		if visible {
			switch action {
			case agentFavorite:
				s.toggleFavorite(session)
			case agentRename:
				s.rename(session)
			case sessionDelete:
				s.delete(session)
			}
		}
		return true
	})
	return event.Result(handled)
}
