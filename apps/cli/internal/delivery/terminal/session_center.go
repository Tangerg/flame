package terminal

import (
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const sessionPreviewRows = 4

const sessionDelete keymap.Action = "delete-session"

type sessionCenterPane struct {
	keys           keymap.Map
	dismiss        func()
	group          *scene.Group
	theme          kit.Theme
	glyphs         kit.Glyphs
	picker         *picker[conversation.Session]
	catalog        sessionCatalog
	dashboard      *agentDashboard
	loadMore       func()
	toggleFavorite func(conversation.Session)
	rename         func(conversation.Session)
	delete         func(conversation.Session)
}

func newSessionCenterPane(theme kit.Theme, glyphs kit.Glyphs, dashboard *agentDashboard, open func(conversation.Session)) *sessionCenterPane {
	center := &sessionCenterPane{theme: theme, glyphs: glyphs, dashboard: dashboard}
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
		placeholder: "search loaded sessions",
		label: func(session conversation.Session) string {
			if dashboard != nil {
				return dashboard.label(session)
			}
			group := "Recent"
			if session.Favorite {
				group = glyphs.Taken + " Favorites"
			}
			return group + format.Separator + displayTitle(session)
		},
		detail: func(session conversation.Session) string {
			age := compactRelativeAge(session.UpdatedAt)
			if dashboard != nil && !dashboard.byWorkspace {
				return workspaceName(displayWorkspace(session.Workspace)) + format.Separator + age
			}
			return age
		},
		same:   func(left, right conversation.Session) bool { return left.ID == right.ID },
		choose: open,
	}
	if dashboard != nil {
		config.source = func(query string, deliver func(string, []conversation.Session, error)) func() {
			rows, pattern := dashboard.matches(center.catalog.items, query)
			deliver(pattern, rows, nil)
			return nil
		}
	}
	center.picker = newPicker(theme, glyphs, config)
	if dashboard != nil {
		center.picker.hint = "loaded sessions"
		center.picker.total = func() int { return len(center.catalog.items) }
		center.picker.indicator = center.agentIndicator
	}
	return center
}

func (s *sessionCenterPane) SetCatalog(catalog sessionCatalog) {
	s.catalog = catalog
	if s.dashboard != nil {
		rows, _ := s.dashboard.matches(catalog.items, s.picker.Query().Text())
		s.picker.SetItems(rows)
		return
	}
	s.picker.SetItems(catalog.items)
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
			if s.dashboard != nil {
				s.drawDashboardHelp(frame.View)
				return
			}
			more := "all sessions loaded"
			if s.catalog.traversal.Cursor() != "" {
				more = firstKey(&s.keys, agentMore) + " load more"
			}
			kit.Label{Text: firstKey(&s.keys, agentFavorite) + " favorite · " + firstKey(&s.keys, agentRename) + " rename · " + firstKey(&s.keys, sessionDelete) + " delete · " + more, Style: s.theme.Subtle, Ellipsis: s.glyphs.Ellipsis}.Draw(frame.View)
		}})
		items := []scene.Item{{Element: header}, {Element: s.picker.Element()}, {Element: preview}, {Element: help}}
		if s.dashboard != nil {
			items = append(items, scene.Item{Element: s.agentInput()}, scene.Item{Element: s.dashboard.completion.panel.Element()})
		}
		s.group = scene.NewGroup(scene.GroupConfig{
			Items:   items,
			Layout:  s.layout,
			Element: scene.ElementConfig{Preview: func(event scene.Event) scene.EventResult { return scene.EventResult{Consumed: s.Handle(event.Input())} }},
		})
	}
	return s.group.Element()
}

func (s *sessionCenterPane) layout(space image.Point, _ []scene.Item) []image.Rectangle {
	w, h := space.X, space.Y
	header, help, panel := 0, min(1, max(0, h-3)), 0
	preview := min(sessionPreviewRows, max(0, h-help-3))
	if d := s.dashboard; d != nil {
		if h >= 8 {
			header = 1
		}
		if h >= 14 {
			help = 2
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
	if s.dashboard != nil {
		if s.dashboard.help && w < 96 {
			areas[1] = grid.Area(0, header, w, min(1, available))
			areas[2] = grid.Area(0, header+1, w, max(0, available-1))
		} else if w >= 96 && available >= 5 {
			split := w * 9 / 20
			areas[1] = grid.Area(0, header, split, available)
			areas[2] = grid.Area(split+2, header, w-split-2, available)
		}
		areas = append(areas, grid.Area(0, h-help-panel, w, panel), s.dashboard.completion.area(grid.Area(0, header, w, available)))
	}
	return areas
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
	session, ok := s.picker.Current()
	if !ok {
		view.Text(0, 1, "No loaded sessions", s.theme.Muted)
		return
	}
	if s.dashboard != nil {
		s.drawAgentPreview(view, session)
		return
	}
	detail := session.Model
	if detail != "" {
		detail += format.Separator
	}
	detail += string(session.Status) + " · updated " + compactRelativeAge(session.UpdatedAt)
	rows := [sessionPreviewRows]text.Line{
		text.Of(displayTitle(session), s.theme.Strong),
		text.Of(displayWorkspace(session.Workspace), s.theme.Context),
		text.Of(detail, s.theme.Subtle),
		text.Of(session.ID, s.theme.Muted),
	}
	for row, line := range rows {
		line.Truncate(width, s.glyphs.Ellipsis).Draw(view, 0, row)
	}
}

func (s *sessionCenterPane) Handle(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok || !key.Down() {
		return false
	}
	if s.dashboard != nil {
		if s.handleDashboardKey(key) {
			return true
		}
		if s.dashboard.editor.Element().FocusedWithin() {
			return false
		}
	}
	var matcher keymap.Matcher
	_, handled := matcher.Handle(&s.keys, key, nil, func(action keymap.Action) bool {
		if action == agentMore {
			if s.loadMore != nil {
				s.loadMore()
			}
			return true
		}
		session, visible := s.picker.Filter().PresentedCurrent()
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
	return handled
}
