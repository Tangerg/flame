package terminal

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const sessionDelete keymap.Action = "delete-session"

// sessionCenterPane lists the loaded sessions and shows what the current one
// last did. The agent dashboard also answers them from here.
type sessionCenterPane struct {
	theme      kit.Theme
	keys       *keymap.Map
	currentID  string
	queue      *workbench.Queue
	needsInput func(string, protocol.SessionStatus) bool
	unsent     func(id string) authoring.Message
	picker     *control.Picker[sessionRow]
	catalog    sessionCatalog
	// untouched reports a session with nothing to return to.
	untouched     func(conversation.Card) bool
	previewID     string
	preview       *sessionPreview
	previewFailed error
	refreshing    bool
	rowsChanged   func()
	// sheet is the dialog around the list. The dashboard is a page.
	sheet *control.Dialog

	dashboard *agentDashboard
	group     *scene.Group
	// grouped rows stand under the name of their workspace. Others name it if
	// they are of several.
	grouped        bool
	several        bool
	dismiss        func()
	loadMore       func()
	toggleFavorite func(conversation.Card)
	rename         func(conversation.Card)
	delete         func(conversation.Card)
}

func (s *sessionCenterPane) Tell(message string) { s.show(control.NewNotice(message)) }

func (s *sessionCenterPane) Warn(message string) { s.show(control.NewWarning(message)) }

func (s *sessionCenterPane) show(latest control.Notice) {
	if s.dashboard == nil {
		s.sheet.Say(latest)
		return
	}
	s.dashboard.said = latest
	s.group.Element().Invalidate()
}

func sessionKeys() *keymap.Map {
	keys := &keymap.Map{}
	for action, key := range map[keymap.Action]rune{agentRename: 'r', agentFavorite: 'f', sessionDelete: 'd', agentMore: 'l'} {
		keys.Bind(action, input.Alt.Rune(key))
		keys.SetPressOnly(action, true)
	}
	return keys
}

// Only a session row has a card. Workspace headings and gaps stay in the picker.
type sessionRow struct {
	card    *conversation.Card
	heading string
}

func (r sessionRow) key() string {
	if r.card == nil {
		return r.heading
	}
	return r.card.ID
}

func chosenSession(row sessionRow, shown bool) (conversation.Card, bool) {
	if !shown || row.card == nil {
		return conversation.Card{}, false
	}
	return *row.card, true
}

func (s *sessionCenterPane) rows(open func(conversation.Card)) control.PickerConfig[sessionRow] {
	return control.PickerConfig[sessionRow]{
		Placeholder: "search sessions",
		Key:         sessionRow.key,
		Label: func(row sessionRow) string {
			title := s.title(*row.card)
			if row.card.Preferences.Favorite {
				return "* " + title
			}
			return title
		},
		Detail:    func(row sessionRow) string { return s.detail(*row.card) },
		Indicator: func(row sessionRow) text.Line { return s.indicator(*row.card) },
		Heading:   func(row sessionRow) (string, bool) { return row.heading, row.card == nil },
		Empty: func() string {
			if s.catalog.traversal.Cursor() != "" {
				return "No matches among the loaded sessions"
			}
			return ""
		},
		Choose: func(row sessionRow) { open(*row.card) },
		Source: func(_ context.Context, query string, deliver func(base.Matches[sessionRow])) {
			rows, pattern := s.matches(query)
			deliver(base.Matches[sessionRow]{Items: rows, Pattern: pattern})
		},
	}
}

func (s *sessionCenterPane) watch() {
	s.picker.List().Subscribe(func() {
		if !s.refreshing {
			s.rowsChanged()
		}
	})
}

func (s *sessionCenterPane) title(session conversation.Card) string {
	if s.dashboard != nil {
		return s.dashboard.title(session)
	}
	return displayTitle(session.Title, promptLabel(s.unsent(session.ID)))
}

func (s *sessionCenterPane) detail(session conversation.Card) string {
	place, when := "", compactRelativeAge(session.LastActivityAt)
	if s.several && !s.grouped {
		place = workspaceName(displayWorkspace(session.Workspace))
	}
	if session.ID == s.currentID {
		when = "current"
	}
	queued := ""
	if count := s.queue.WaitingCount(session.ID); count > 0 {
		queued = fmt.Sprintf("%d queued", count)
	}
	drafted := ""
	if !s.unsent(session.ID).IsEmpty() {
		drafted = "draft"
	}
	return control.JoinLabels(notableState(session), queued, drafted, place, when)
}

func (s *sessionCenterPane) indicator(session conversation.Card) text.Line {
	dot, style := s.theme.Glyphs.Taken, s.theme.Accent
	switch session.Activity {
	case protocol.SessionStatusWaiting:
		style = s.theme.Warning
	case protocol.SessionStatusIdle:
		style = outcomeStyle(s.theme, session.LastEnding())
		switch session.LastEnding() {
		case runoutcome.Failed, runoutcome.Lost:
			dot = "!"
		case runoutcome.Canceled, runoutcome.TimedOut, "":
			dot = s.theme.Glyphs.Free
		}
	}
	return text.Of(dot+" ", style)
}

func (s *sessionCenterPane) replaceCatalogRows(catalog sessionCatalog) {
	s.catalog = catalog
	s.refreshRows()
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
		if session, _ := list.At(i); session.key() == selected.key() {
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

func (s *sessionCenterPane) matches(query string) ([]sessionRow, string) {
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
	rows := s.listed()
	// An untouched session has nothing but its ID to be found by.
	if slices.ContainsFunc(filters, func(filter sessionFilter) bool { return filter.key == "id" }) {
		rows = slices.Clone(s.catalog.items)
	}
	for _, filter := range filters {
		rows = slices.DeleteFunc(rows, func(session conversation.Card) bool {
			return !s.matchesFilter(session, filter)
		})
	}
	s.several = slices.ContainsFunc(rows, func(session conversation.Card) bool {
		return session.Workspace.Path != rows[0].Workspace.Path
	})
	if d := s.dashboard; d != nil {
		s.sortAgents(rows)
		s.grouped = d.byWorkspace && len(pattern) == 0
	}
	choices := make([]sessionRow, 0, len(rows))
	for i := range rows {
		if s.grouped && (i == 0 || rows[i].Workspace.Path != rows[i-1].Workspace.Path) {
			if i > 0 {
				choices = append(choices, sessionRow{})
			}
			choices = append(choices, sessionRow{heading: displayWorkspace(rows[i].Workspace)})
		}
		choices = append(choices, sessionRow{card: &rows[i]})
	}
	return choices, strings.Join(pattern, " ")
}

// listed are the loaded sessions that somebody may want back.
func (s *sessionCenterPane) listed() []conversation.Card {
	return slices.DeleteFunc(slices.Clone(s.catalog.items), s.untouched)
}

func (s *sessionCenterPane) matchesFilter(session conversation.Card, filter sessionFilter) bool {
	contains := func(value string) bool { return strings.Contains(strings.ToLower(value), filter.value) }
	switch filter.key {
	case "a":
		return contains(s.title(session)) || s.dashboard != nil && contains(s.dashboard.openingLabels[session.ID])
	case "s":
		return strings.HasPrefix(strings.ToLower(agentState(session)), filter.value) || strings.HasPrefix(string(s.standing(session)), filter.value) ||
			session.Preferences.Favorite && strings.HasPrefix("favorite", filter.value)
	case "w":
		return contains(displayWorkspace(session.Workspace))
	case "id":
		return contains(session.ID)
	case "m":
		return contains(session.DefaultModel().Provider + "/" + session.DefaultModel().Model)
	}
	return false
}

// act runs an action on the session that the screen shows as current.
func (s *sessionCenterPane) act(action keymap.Action) bool {
	if action == agentMore {
		s.loadMore()
		return true
	}
	session, shown := chosenSession(s.picker.List().PresentedCurrent())
	if !shown {
		return true
	}
	switch action {
	case agentFavorite:
		s.toggleFavorite(session)
	case agentRename:
		s.rename(session)
	case sessionDelete:
		s.delete(session)
	}
	return true
}

func (s *sessionCenterPane) hints() []control.Hint {
	hint := func(action keymap.Action, label string) control.Hint {
		return control.Hint{Key: control.FirstKey(s.keys, action), Label: label, Action: action}
	}
	var hints []control.Hint
	if session, ok := chosenSession(s.picker.Visible()); ok {
		favorite := "favorite"
		if session.Preferences.Favorite {
			favorite = "unfavorite"
		}
		hints = append(hints, hint(agentRename, "rename"), hint(agentFavorite, favorite), hint(sessionDelete, "delete"))
	}
	if s.catalog.traversal.Cursor() != "" {
		hints = append(hints, hint(agentMore, "more"))
	}
	return hints
}

// standing is what a session means to the user. One whose queue rests waits for
// them as much as one with a question.
func (s *sessionCenterPane) standing(session conversation.Card) protocol.SessionStatus {
	if s.needsInput(session.ID, session.Activity) {
		return protocol.SessionStatusWaiting
	}
	return session.Activity
}

func agentState(session conversation.Card) string {
	if session.Activity == protocol.SessionStatusIdle && session.LastEnding() != "" {
		return conversation.Ending(session.LastEnding())
	}
	return string(session.Activity)
}

// notableState leaves out settled agents, which need no word. The others must
// not depend on the color of their dot.
func notableState(session conversation.Card) string {
	switch state := agentState(session); state {
	case string(protocol.SessionStatusIdle), string(runoutcome.Completed):
		return ""
	default:
		return state
	}
}
