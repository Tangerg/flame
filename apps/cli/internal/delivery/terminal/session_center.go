package terminal

import (
	"image"
	"path/filepath"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const sessionPreviewRows = 4

type sessionCenterPane struct {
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
	center.picker = newPicker(theme, glyphs, pickerConfig[conversation.Session]{
		placeholder: "search loaded sessions",
		label: func(session conversation.Session) string {
			if dashboard != nil {
				return dashboard.label(session, glyphs)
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
				return filepath.Base(displayWorkspace(session.Workspace)) + format.Separator + age
			}
			return age
		},
		same:   func(left, right conversation.Session) bool { return left.ID == right.ID },
		choose: open,
	})
	if dashboard != nil {
		center.picker.hint = "loaded sessions"
	}
	return center
}

func (s *sessionCenterPane) SetCatalog(catalog sessionCatalog) {
	s.catalog = catalog
	items := catalog.items
	if s.dashboard != nil {
		items = s.dashboard.sorted(items)
	}
	s.picker.SetItems(items)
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
				more = "alt+l load more"
			}
			kit.Label{Text: "alt+f favorite · alt+r rename · alt+d delete · " + more, Style: s.theme.Subtle, Ellipsis: s.glyphs.Ellipsis}.Draw(frame.View)
		}})
		s.group = scene.NewGroup(scene.GroupConfig{
			Items:   []scene.Item{{Element: header}, {Element: s.picker.Element()}, {Element: preview}, {Element: help}},
			Layout:  s.layout,
			Element: scene.ElementConfig{Preview: func(event scene.Event) scene.EventResult { return scene.EventResult{Consumed: s.Handle(event.Input())} }},
		})
	}
	return s.group.Element()
}

func (s *sessionCenterPane) layout(space image.Point, _ []scene.Item) []image.Rectangle {
	w, h := space.X, space.Y
	header, help := 0, min(1, max(0, h-3))
	preview := min(sessionPreviewRows, max(0, h-help-3))
	if s.dashboard != nil {
		header = min(1, max(0, h-4))
		if h >= 14 {
			help = 2
		}
		if w >= 96 && h >= 11 {
			split := w * 9 / 20
			height := h - header - help
			return []image.Rectangle{
				grid.Area(0, 0, w, header), grid.Area(0, header, split, height),
				grid.Area(split+2, header, w-split-2, height), grid.Area(0, h-help, w, help),
			}
		}
		preview = min(10, max(0, (h-header-help-3)/2))
	}
	list := h - header - help - preview
	return []image.Rectangle{
		grid.Area(0, 0, w, header), grid.Area(0, header, w, list),
		grid.Area(0, header+list, w, preview), grid.Area(0, h-help, w, help),
	}
}

func (s *sessionCenterPane) drawPreview(view grid.View) {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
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
	if s.dashboard != nil && s.handleDashboardKey(key) {
		return true
	}
	if key.Mods != input.Alt {
		return false
	}
	s.picker.cancelPress()
	if key.Rune == 'l' {
		if s.loadMore != nil {
			s.loadMore()
		}
		return true
	}
	act, known := s.sessionShortcut(key.Rune)
	if !known {
		return false
	}
	if session, selected := s.picker.Current(); selected && act != nil {
		act(session)
	}
	return true
}

func (s *sessionCenterPane) sessionShortcut(key rune) (func(conversation.Session), bool) {
	switch key {
	case 'f':
		return s.toggleFavorite, true
	case 'r':
		return s.rename, true
	case 'd':
		return s.delete, true
	default:
		return nil, false
	}
}
