package history

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/pagination"
)

// Query selects the messages that contain every word, newest first.
type Query struct {
	Words []string
	// SessionID asks for every matching message of one Session. Without it each
	// Session counts once, with its newest match.
	SessionID string
	Within    *Place
	Before    time.Time
	Cursor    string
	Limit     int
}

// Place is where a Session works. Its project decides, and the folder does for
// a Session without one.
type Place struct{ ProjectID, WorkspaceID string }

type Match struct {
	Session Session
	Message Message
	// Matches counts the matching messages of the Session.
	Matches int
}

const searchNamespace = "session-search.matches"

func (x *Index) Find(ctx context.Context, query Query) (pagination.Page[Match], error) {
	var empty pagination.Page[Match]
	phrase := expression(query.Words)
	scope := []string{phrase, query.SessionID, query.Before.UTC().Format(time.RFC3339Nano)}
	from := "messages m"
	conditions := []string{"TRUE"}
	var arguments []any
	where := func(condition string, values ...any) {
		conditions = append(conditions, condition)
		arguments = append(arguments, values...)
	}
	if phrase != "" {
		from = "message_words JOIN messages m ON m.id=message_words.rowid"
		where("message_words MATCH ?", phrase)
	}
	if place := query.Within; place != nil {
		if place.ProjectID != "" {
			where("m.session_id IN (SELECT id FROM sessions WHERE project_id=?)", place.ProjectID)
			scope = append(scope, "project", place.ProjectID)
		} else {
			where("m.session_id IN (SELECT id FROM sessions WHERE project_id='' AND workspace_id=?)", place.WorkspaceID)
			scope = append(scope, "workspace", place.WorkspaceID)
		}
	}
	if !query.Before.IsZero() {
		where("m.sent_at<?", query.Before.UnixMicro())
	}

	// Continue after choosing each Session's newest match. Filtering the
	// messages first would put the same Session back on every page.
	columns, group := "max(m.ordinal) AS ordinal, count(*) AS matches", " GROUP BY m.session_id"
	if query.SessionID != "" {
		where("m.session_id=?", query.SessionID)
		columns, group = "m.ordinal, count(*) OVER () AS matches", ""
	}
	key, err := pagination.Decode(query.Cursor, searchNamespace, scope)
	if err != nil {
		return empty, err
	}
	after := ""
	if len(key) > 0 {
		if len(key) != 3 {
			return empty, pagination.ErrInvalidCursor
		}
		sent, err := strconv.ParseInt(key[0], 10, 64)
		if err != nil {
			return empty, pagination.ErrInvalidCursor
		}
		ordinal, err := strconv.ParseInt(key[2], 10, 64)
		if err != nil {
			return empty, pagination.ErrInvalidCursor
		}
		after = " WHERE (m.sent_at,s.id,m.ordinal)<(?,?,?)"
		arguments = append(arguments, sent, key[1], ordinal)
	}
	matches := make([]Match, query.Limit+1)
	rows, err := x.db.QueryContext(ctx, `WITH found AS (
			SELECT m.session_id, `+columns+` FROM `+from+` WHERE `+strings.Join(conditions, " AND ")+group+`
		)
		SELECT s.id, s.history_id, s.title, m.item_id, m.author, m.sent_at, m.ordinal, f.matches
		FROM found f JOIN messages m ON m.session_id=f.session_id AND m.ordinal=f.ordinal
		JOIN sessions s ON s.id=m.session_id`+after+`
		ORDER BY m.sent_at DESC, s.id DESC, m.ordinal DESC LIMIT ?`, append(arguments, len(matches))...)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		match := &matches[count]
		var sent int64
		if err := rows.Scan(&match.Session.ID, &match.Session.HistoryID, &match.Session.Title,
			&match.Message.ItemID, &match.Message.Author, &sent, &match.Message.Ordinal, &match.Matches); err != nil {
			return empty, err
		}
		match.Message.SentAt = time.UnixMicro(sent).UTC()
		count++
	}
	if err := rows.Err(); err != nil {
		return empty, err
	}
	return pagination.PageOf(matches[:count], query.Limit, searchNamespace, scope, func(match Match) []string {
		return []string{
			strconv.FormatInt(match.Message.SentAt.UnixMicro(), 10),
			match.Session.ID,
			strconv.FormatInt(match.Message.Ordinal, 10),
		}
	})
}
