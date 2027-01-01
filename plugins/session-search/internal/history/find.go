package history

import (
	"context"
	"strings"
	"time"
)

// Query selects the messages that contain every word, newest first.
type Query struct {
	Words []string
	// SessionID asks for every matching message of one Session. Without it each
	// Session counts once, with its newest match.
	SessionID string
	Within    *Place
	Before    time.Time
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

func (x *Index) Find(ctx context.Context, query Query) ([]Match, error) {
	from := `messages m JOIN sessions s ON s.id=m.session_id`
	conditions := []string{`TRUE`}
	var arguments []any
	where := func(condition string, values ...any) {
		conditions = append(conditions, condition)
		arguments = append(arguments, values...)
	}
	if len(query.Words) > 0 {
		from = `message_words JOIN messages m ON m.id=message_words.rowid JOIN sessions s ON s.id=m.session_id`
		where(`message_words MATCH ?`, expression(query.Words))
	}
	if query.SessionID != "" {
		where(`s.id=?`, query.SessionID)
	}
	if place := query.Within; place != nil {
		where(`s.project_id=? AND (s.project_id<>'' OR s.workspace_id=?)`, place.ProjectID, place.WorkspaceID)
	}
	if !query.Before.IsZero() {
		where(`m.sent_at<?`, query.Before.UnixMicro())
	}
	arguments = append(arguments, query.SessionID, query.Limit)
	rows, err := x.db.QueryContext(ctx, `WITH found AS (
			SELECT s.id, s.history_id, s.title, m.item_id, m.author, m.sent_at, m.ordinal,
				row_number() OVER (PARTITION BY s.id ORDER BY m.ordinal DESC) AS place,
				count(*) OVER (PARTITION BY s.id) AS matches
			FROM `+from+` WHERE `+strings.Join(conditions, ` AND `)+`
		)
		SELECT id, history_id, title, item_id, author, sent_at, ordinal, matches FROM found
		WHERE place=1 OR ?<>'' ORDER BY sent_at DESC, id, ordinal DESC LIMIT ?`, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var matches []Match
	for rows.Next() {
		var match Match
		var sent int64
		if err := rows.Scan(&match.Session.ID, &match.Session.HistoryID, &match.Session.Title,
			&match.Message.ItemID, &match.Message.Author, &sent, &match.Message.Ordinal, &match.Matches); err != nil {
			return nil, err
		}
		match.Message.SentAt = time.UnixMicro(sent).UTC()
		matches = append(matches, match)
	}
	return matches, rows.Err()
}
