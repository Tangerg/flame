package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ApprovalRuleStore struct{ db *database }

func newApprovalRuleStore(db *database) *ApprovalRuleStore {
	return &ApprovalRuleStore{db: db}
}

// Remember records the rules that an answer decides for later calls too. One
// that is already recorded needs nothing more.
func (a *ApprovalRuleStore) Remember(ctx context.Context, rules []approval.Rule) error {
	return a.db.write(ctx, func(ctx context.Context) error {
		for _, rule := range rules {
			var recorded bool
			if err := a.db.connection(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM approval_rules WHERE id=? AND version=?)`, rule.ID(), rule.Stamp().Version).Scan(&recorded); err != nil {
				return fmt.Errorf("persistence: read approval rule: %w", err)
			}
			if recorded {
				continue
			}
			if err := a.Add(ctx, rule); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *ApprovalRuleStore) Add(ctx context.Context, r approval.Rule) error {
	return a.db.write(ctx, func(ctx context.Context) error {
		_, err := a.db.connection(ctx).ExecContext(ctx, putApprovalRuleSQL, approvalRuleArgs(r)...)
		if isUniqueViolation(err) {
			return approval.ErrRuleConflict
		}
		if err != nil {
			return fmt.Errorf("persistence: create approval rule: %w", err)
		}
		return nil
	})
}

// Remove says when the rule had been created.
func (a *ApprovalRuleStore) Remove(ctx context.Context, target approval.RuleTarget) (time.Time, error) {
	return scopedValue(ctx, a.db.write, func(ctx context.Context) (time.Time, error) {
		var created string
		err := a.db.connection(ctx).QueryRowContext(ctx, "DELETE FROM approval_rules WHERE id=? AND version=? RETURNING created_at", target.ID, target.Version).Scan(&created)
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, approval.ErrRuleChanged
		}
		if err != nil {
			return time.Time{}, fmt.Errorf("persistence: remove approval rule: %w", err)
		}
		return time.Parse(time.RFC3339Nano, created)
	})
}

func (a *ApprovalRuleStore) Visible(ctx context.Context, sessionID identity.SessionID, workspaceID string, limit int) ([]approval.Rule, error) {
	return scopedValue(ctx, a.db.read, func(ctx context.Context) ([]approval.Rule, error) {
		if limit <= 0 || limit > approval.MaximumVisibleRules+1 {
			return nil, fmt.Errorf("persistence: list approval rules: invalid limit %d", limit)
		}
		rows, err := a.db.connection(ctx).QueryContext(ctx, `SELECT id, version, created_at, expires_at, selector, subject_workspace, scope, scope_key,
		        tool_kind, tool_source, tool_name, tool_authority, subject_type, subject, decision
		   FROM approval_rules
		 WHERE session_id = ?
		    OR (scope = 'workspace' AND ? <> '' AND scope_key = ?)
		    OR scope = 'global'
		 ORDER BY scope, scope_key, tool_kind, tool_source, tool_name, subject_type, subject, id
		 LIMIT ?`, sessionID, workspaceID, workspaceID, limit)
		if err != nil {
			return nil, fmt.Errorf("persistence: list approval rules: %w", err)
		}
		defer rows.Close()
		var out []approval.Rule
		for rows.Next() {
			var created, expires, selector, scope, scopeKey, decision, source, name string
			var stamp approval.RuleStamp
			var subject approval.Subject
			var kind tool.SourceKind
			var covered tool.Identity
			if err := rows.Scan(&stamp.ID, &stamp.Version, &created, &expires, &selector, &subject.WorkspaceID, &scope, &scopeKey, &kind, &source, &name, &covered.Authority, &subject.Type, &subject.Value, &decision); err != nil {
				return nil, fmt.Errorf("persistence: scan approval rule: %w", err)
			}
			if covered.Ref, err = tool.Restore(kind, source, name); err != nil {
				return nil, fmt.Errorf("persistence: decode approval rule %q tool: %w", stamp.ID, err)
			}
			ruleScope, err := approval.RestoreRuleScope(approval.Scope(scope), scopeKey)
			if err != nil {
				return nil, fmt.Errorf("persistence: decode approval rule %q: %w", stamp.ID, err)
			}
			stamp.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
			if err != nil {
				return nil, fmt.Errorf("persistence: invalid approval creation: %w", err)
			}
			if expires != "" {
				stamp.ExpiresAt, err = time.Parse(time.RFC3339Nano, expires)
				if err != nil {
					return nil, fmt.Errorf("persistence: invalid approval expiry: %w", err)
				}
			}
			r, err := approval.NewRule(stamp, ruleScope, covered, subject, approval.Decision(decision))
			if err != nil {
				return nil, fmt.Errorf("persistence: decode approval rule %q: %w", stamp.ID, err)
			}
			if selector != r.Selector() {
				return nil, fmt.Errorf("persistence: approval rule %q is stored under another rule's identity", stamp.ID)
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("persistence: list approval rules: %w", err)
		}
		return out, nil
	})
}

func (a *ApprovalRuleStore) DeleteSession(ctx context.Context, sessionID identity.SessionID) error {
	return a.db.write(ctx, func(ctx context.Context) error {
		if err := validateResource("delete session approval rules", sessionID); err != nil {
			return err
		}
		if _, err := a.db.connection(ctx).ExecContext(ctx, `DELETE FROM approval_rules WHERE session_id = ?`, sessionID); err != nil {
			return fmt.Errorf("persistence: delete session approval rules: %w", err)
		}
		return nil
	})
}

func approvalRulesSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS approval_rules (
 id TEXT PRIMARY KEY,
 version TEXT NOT NULL,
 created_at TEXT NOT NULL,
 expires_at TEXT NOT NULL,
 selector TEXT NOT NULL UNIQUE,
 subject_workspace TEXT NOT NULL,
 scope TEXT NOT NULL CHECK (%[1]s),
 scope_key TEXT NOT NULL DEFAULT '',
 session_id TEXT GENERATED ALWAYS AS (CASE WHEN scope = '%[2]s' THEN scope_key END)
    VIRTUAL REFERENCES sessions(id) ON DELETE CASCADE,
 %[4]s,
 tool_authority TEXT NOT NULL,
 subject_type TEXT NOT NULL CHECK (subject_type IN ('all','exact','glob')),
 subject TEXT NOT NULL,
 decision TEXT NOT NULL CHECK (decision IN ('allow','deny')),
 CHECK ((scope = '%[3]s') = (scope_key = '')),
 CHECK ((subject_type = 'all' AND subject = '') OR (subject_type <> 'all' AND subject <> ''))
)`, oneOf("scope", approval.ScopeSession, approval.ScopeWorkspace, approval.ScopeGlobal), approval.ScopeSession, approval.ScopeGlobal, toolColumns())
}

const putApprovalRuleSQL = `INSERT INTO approval_rules
 (id,scope,scope_key,tool_kind,tool_source,tool_name,tool_authority,subject_type,subject,decision,version,created_at,expires_at,selector,subject_workspace)
 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`

func approvalRuleArgs(r approval.Rule) []any {
	covered, subject := r.Tool(), r.Subject()
	stamp := r.Stamp()
	var expires string
	if !stamp.ExpiresAt.IsZero() {
		expires = stamp.ExpiresAt.UTC().Format(time.RFC3339Nano)
	}
	args := append([]any{r.ID(), string(r.Scope().Kind()), r.Scope().Key()}, toolArgs(covered.Ref)...)
	return append(args, covered.Authority, string(subject.Type), subject.Value, string(r.Decision()), stamp.Version, stamp.CreatedAt.UTC().Format(time.RFC3339Nano), expires, r.Selector(), subject.WorkspaceID)
}
