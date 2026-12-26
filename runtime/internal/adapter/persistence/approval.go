package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type ApprovalRuleStore struct{ db *database }

func newApprovalRuleStore(db *database) *ApprovalRuleStore {
	return &ApprovalRuleStore{db: db}
}

// Remember records the rules that an answer decides for later calls too. One
// that is already recorded needs nothing more.
func (a *ApprovalRuleStore) Remember(ctx context.Context, rules []approval.Rule) error {
	return a.db.write(ctx, func(tx context.Context) error {
		for _, rule := range rules {
			var recorded bool
			if err := a.db.connection(tx).QueryRowContext(tx, `SELECT EXISTS(SELECT 1 FROM approval_rules WHERE id=? AND version=?)`, rule.ID(), rule.Stamp().Version).Scan(&recorded); err != nil {
				return fmt.Errorf("sqlite: read approval rule: %w", err)
			}
			if recorded {
				continue
			}
			if err := a.Add(tx, rule); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *ApprovalRuleStore) Add(ctx context.Context, r approval.Rule) error {
	return a.db.write(ctx, func(tx context.Context) error {
		_, err := a.db.connection(tx).ExecContext(tx, putApprovalRuleSQL, approvalRuleArgs(r)...)
		if isUniqueViolation(err) {
			return approval.ErrRuleConflict
		}
		if err != nil {
			return fmt.Errorf("sqlite: create approval rule: %w", err)
		}
		return nil
	})
}

// Remove says when the rule had been created.
func (a *ApprovalRuleStore) Remove(ctx context.Context, target approval.RuleTarget) (time.Time, error) {
	return scopedValue(ctx, a.db.write, func(tx context.Context) (time.Time, error) {
		var created string
		err := a.db.connection(tx).QueryRowContext(tx, "DELETE FROM approval_rules WHERE id=? AND version=? RETURNING created_at", target.ID, target.Version).Scan(&created)
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, approval.ErrRuleChanged
		}
		if err != nil {
			return time.Time{}, fmt.Errorf("sqlite: remove approval rule: %w", err)
		}
		return time.Parse(time.RFC3339Nano, created)
	})
}

func (a *ApprovalRuleStore) Visible(ctx context.Context, sessionID identity.SessionID, workspaceID string, limit int) ([]approval.Rule, error) {
	return scopedValue(ctx, a.db.read, func(ctx context.Context) ([]approval.Rule, error) {
		if limit <= 0 || limit > approval.MaximumVisibleRules+1 {
			return nil, fmt.Errorf("sqlite: list approval rules: invalid limit %d", limit)
		}
		rows, err := a.db.connection(ctx).QueryContext(ctx, `SELECT r.id,r.version,r.created_at,r.expires_at,r.selector,r.subject_workspace,r.scope, r.scope_key, r.tool_kind, r.tool_name, s.origin, s.installation_id, s.name,
		        r.source_fingerprint, r.subject_type, r.subject, r.decision
		   FROM approval_rules r LEFT JOIN mcp_sources s ON s.id = r.mcp_source
		 WHERE r.session_id = ?
		    OR (r.scope = 'workspace' AND ? <> '' AND r.scope_key = ?)
		    OR r.scope = 'global'
		 ORDER BY r.scope, r.scope_key, r.tool_kind, s.origin <> 'user', s.installation_id, s.name, r.tool_name, r.subject_type, r.subject, r.id
		 LIMIT ?`, sessionID, workspaceID, workspaceID, limit)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list approval rules: %w", err)
		}
		defer rows.Close()
		var out []approval.Rule
		for rows.Next() {
			var created, expires, selector, scope, scopeKey, decision, kind, name, fingerprint string
			var stamp approval.RuleStamp
			var subject approval.Subject
			var source storedMCPSource
			if err := rows.Scan(&stamp.ID, &stamp.Version, &created, &expires, &selector, &subject.WorkspaceID, &scope, &scopeKey, &kind, &name, &source.origin, &source.installation, &source.name, &fingerprint, &subject.Type, &subject.Value, &decision); err != nil {
				return nil, fmt.Errorf("sqlite: scan approval rule: %w", err)
			}
			ref, err := decodeRuleTool(kind, name, source)
			if err != nil {
				return nil, fmt.Errorf("sqlite: decode approval rule %q tool: %w", stamp.ID, err)
			}
			var digest framevalue.Digest
			if err := digest.UnmarshalText([]byte(fingerprint)); err != nil {
				return nil, fmt.Errorf("sqlite: decode approval rule %q fingerprint: %w", stamp.ID, err)
			}
			ruleScope, err := approval.RestoreRuleScope(approval.Scope(scope), scopeKey)
			if err != nil {
				return nil, fmt.Errorf("sqlite: decode approval rule %q: %w", stamp.ID, err)
			}
			stamp.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
			if err != nil {
				return nil, fmt.Errorf("sqlite: invalid approval creation: %w", err)
			}
			if expires != "" {
				stamp.ExpiresAt, err = time.Parse(time.RFC3339Nano, expires)
				if err != nil {
					return nil, fmt.Errorf("sqlite: invalid approval expiry: %w", err)
				}
			}
			r, err := approval.NewRule(stamp, ruleScope, ref, digest, subject, approval.Decision(decision))
			if err != nil {
				return nil, fmt.Errorf("sqlite: decode approval rule %q: %w", stamp.ID, err)
			}
			if selector != r.Selector() {
				return nil, fmt.Errorf("sqlite: approval rule %q is stored under another rule's identity", stamp.ID)
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: list approval rules: %w", err)
		}
		return out, nil
	})
}

func (a *ApprovalRuleStore) DeleteSession(ctx context.Context, sessionID identity.SessionID) error {
	return a.db.write(ctx, func(ctx context.Context) error {
		if err := validateResource("delete Session approval rules", sessionID); err != nil {
			return err
		}
		if _, err := a.db.connection(ctx).ExecContext(ctx, `DELETE FROM approval_rules WHERE session_id = ?`, sessionID); err != nil {
			return fmt.Errorf("sqlite: delete session approval rules: %w", err)
		}
		return nil
	})
}

func approvalRulesSchema() string {
	kinds := make([]string, 0, len(tool.RefKinds()))
	for _, kind := range tool.RefKinds() {
		kinds = append(kinds, string(kind))
	}
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS approval_rules (
 id TEXT PRIMARY KEY,
 version TEXT NOT NULL,
 created_at TEXT NOT NULL,
 expires_at TEXT NOT NULL,
 selector TEXT NOT NULL UNIQUE,
 subject_workspace TEXT NOT NULL,
 scope TEXT NOT NULL CHECK (scope IN (%[1]s)),
 scope_key TEXT NOT NULL DEFAULT '',
 session_id TEXT GENERATED ALWAYS AS (CASE WHEN scope = '%[5]s' THEN scope_key END)
    VIRTUAL REFERENCES sessions(id) ON DELETE CASCADE,
 tool_kind TEXT NOT NULL CHECK (tool_kind IN (%[2]s)),
 tool_name TEXT NOT NULL CHECK (tool_name <> ''),
 mcp_source INTEGER REFERENCES mcp_sources(id) ON DELETE CASCADE,
 source_fingerprint TEXT NOT NULL,
 subject_type TEXT NOT NULL CHECK (subject_type IN ('all','exact','glob')),
 subject TEXT NOT NULL,
 decision TEXT NOT NULL CHECK (decision IN ('allow','deny')),
 CHECK ((scope = '%[3]s') = (scope_key = '')),
 CHECK ((subject_type = 'all' AND subject = '') OR (subject_type <> 'all' AND subject <> '')),
 CHECK ((tool_kind = '%[4]s') = (mcp_source IS NOT NULL))
)`, sqlValues(string(approval.ScopeSession), string(approval.ScopeWorkspace), string(approval.ScopeGlobal)), sqlValues(kinds...), approval.ScopeGlobal, tool.MCPKind, approval.ScopeSession)
}

const putApprovalRuleSQL = `INSERT INTO approval_rules
 (id,scope,scope_key,tool_kind,tool_name,mcp_source,source_fingerprint,subject_type,subject,decision,version,created_at,expires_at,selector,subject_workspace)
 VALUES (?,?,?,?,?,` + mcpSourceIDQuery + `,?,?,?,?,?,?,?,?,?)`

func approvalRuleArgs(r approval.Rule) []any {
	ref := r.Tool()
	args := []any{r.ID(), string(r.Scope().Kind()), r.Scope().Key(), string(ref.Kind())}
	var source []any
	switch ref.Kind() {
	case tool.BuiltInKind:
		name, _ := ref.BuiltIn()
		args = append(args, string(name))
		source = noMCPSource()
	case tool.MCPKind:
		server, remote, _ := ref.MCP()
		args = append(args, remote.String())
		source = mcpSourceArgs(server)
	}
	args = append(args, source...)
	subject := r.Subject()
	stamp := r.Stamp()
	var expires string
	if !stamp.ExpiresAt.IsZero() {
		expires = stamp.ExpiresAt.UTC().Format(time.RFC3339Nano)
	}
	return append(args, r.SourceFingerprint().String(), string(subject.Type), subject.Value, string(r.Decision()), stamp.Version, stamp.CreatedAt.UTC().Format(time.RFC3339Nano), expires, r.Selector(), subject.WorkspaceID)
}

func decodeRuleTool(kind, name string, source storedMCPSource) (tool.Ref, error) {
	switch tool.RefKind(kind) {
	case tool.BuiltInKind:
		return tool.BuiltIn(builtincontract.Name(name))
	case tool.MCPKind:
		server, err := source.id()
		if err != nil {
			return tool.Ref{}, err
		}
		remote, err := mcpserver.ParseRemoteToolName(name)
		if err != nil {
			return tool.Ref{}, err
		}
		return tool.MCP(server, remote)
	default:
		return tool.Ref{}, fmt.Errorf("sqlite: unknown tool kind %q", kind)
	}
}

func sqlValues(values ...string) string {
	quoted := make([]string, len(values))
	for index, value := range values {
		quoted[index] = "'" + strings.ReplaceAll(value, "'", "''") + "'"
	}
	return strings.Join(quoted, ", ")
}
