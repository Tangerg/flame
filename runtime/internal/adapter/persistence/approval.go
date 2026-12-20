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

func (a *ApprovalRuleStore) Remember(ctx context.Context, expected string, rules []approval.Rule) error {
	if len(rules) == 0 {
		return nil
	}
	return a.db.write(ctx, func(tx context.Context) error {
		db := a.db.connection(tx)
		var version string
		if err := db.QueryRowContext(tx, "SELECT rules_version FROM approval_policy WHERE id=1").Scan(&version); err != nil {
			return err
		}
		if version != expected {
			return approval.ErrRuleConflict
		}
		for _, rule := range rules {
			var existing bool
			if err := db.QueryRowContext(tx, `SELECT EXISTS(SELECT 1 FROM approval_rules WHERE id=? AND version=?)`, rule.ID(), rule.Stamp().Version).Scan(&existing); err != nil {
				return err
			}
			if existing {
				continue
			}
			if err := a.insert(tx, rule); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *ApprovalRuleStore) insert(ctx context.Context, r approval.Rule) error {
	_, err := a.db.connection(ctx).ExecContext(ctx, putApprovalRuleSQL, approvalRuleArgs(r)...)
	if isUniqueViolation(err) {
		return approval.ErrRuleConflict
	}
	if err != nil {
		return fmt.Errorf("sqlite: create approval rule: %w", err)
	}
	return nil
}

func (a *ApprovalRuleStore) Save(ctx context.Context, r approval.Rule, priorVersion string) error {
	return a.db.write(ctx, func(tx context.Context) error {
		if priorVersion != "" {
			if err := a.Delete(tx, r.ID(), priorVersion); err != nil {
				return err
			}
		}
		return a.insert(tx, r)
	})
}

func (a *ApprovalRuleStore) Lookup(ctx context.Context, id string) (approval.RuleStamp, error) {
	return scopedValue(ctx, a.db.read, func(ctx context.Context) (approval.RuleStamp, error) {
		stamp := approval.RuleStamp{ID: id}
		var created string
		err := a.db.connection(ctx).QueryRowContext(ctx, "SELECT version,created_at FROM approval_rules WHERE id = ?", id).Scan(&stamp.Version, &created)
		if errors.Is(err, sql.ErrNoRows) {
			return approval.RuleStamp{}, approval.ErrRuleConflict
		}
		if err != nil {
			return approval.RuleStamp{}, fmt.Errorf("sqlite: read approval rule: %w", err)
		}
		stamp.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
		return stamp, err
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

func (a *ApprovalRuleStore) Delete(ctx context.Context, id, version string) error {
	return a.db.write(ctx, func(tx context.Context) error {
		result, err := a.db.connection(tx).ExecContext(tx, "DELETE FROM approval_rules WHERE id=? AND version=?", id, version)
		if err != nil {
			return fmt.Errorf("sqlite: delete approval rule: %w", err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return approval.ErrRuleConflict
		}
		return nil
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
