package persistence

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/google/uuid"
)

// Canonical postorder places the owning Run last in every parked or accepted tree.
const pendingRootRunSQL = `json_extract(pending, '$.continuations[#-1].runId')`

func oneOf[T ~string](column string, values ...T) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = "'" + string(value) + "'"
	}
	return column + " IN (" + strings.Join(quoted, ",") + ")"
}

const retireExchange = `UPDATE model_calls SET request=NULL,response=NULL,failure=''`
const retireSessionExchanges = retireExchange + ` WHERE session_id=OLD.id AND run_id IS NULL AND request IS NOT NULL;`

func currentSchema() []string {
	firstExactInteger := exactint.First().Value()
	stmts := []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS project_background_policy (
			project_id TEXT PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
			revision INTEGER NOT NULL CHECK (revision > 0),
			paused INTEGER NOT NULL CHECK (paused IN (0, 1)),
			max_active INTEGER NOT NULL CHECK (max_active BETWEEN %[1]d AND %[2]d),
			max_daily_runs INTEGER NOT NULL CHECK (max_daily_runs BETWEEN %[1]d AND %[3]d)
		)`, project.MinBackgroundRuns, project.MaxActiveBackgroundRuns, project.MaxDailyBackgroundRuns),
		`CREATE TABLE IF NOT EXISTS project_background_runs (
			run_id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			session_id TEXT NOT NULL,
			installation_id TEXT NOT NULL,
			release_digest TEXT NOT NULL,
			contribution TEXT NOT NULL,
			contract TEXT NOT NULL,
			contract_digest TEXT NOT NULL,
			source_name TEXT NOT NULL,
			source_id TEXT NOT NULL,
			source_version TEXT NOT NULL,
			title TEXT NOT NULL,
			admitted_at INTEGER NOT NULL,
			` + retiredEnding.Definition() + `,
			UNIQUE (installation_id, contribution, source_name, source_id, source_version)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_background_recent
			ON project_background_runs (project_id, admitted_at DESC, run_id DESC)`,
		`CREATE TABLE IF NOT EXISTS plugin_distribution_packages (name TEXT PRIMARY KEY CHECK (name <> ''))`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS projects (
			id           TEXT    PRIMARY KEY,
			name         TEXT    NOT NULL CHECK (name <> ''),
 name_search TEXT NOT NULL,
			instructions TEXT    NOT NULL DEFAULT '',
			archived     INTEGER NOT NULL DEFAULT %[4]d CHECK (archived IN (%[4]d, %[5]d)),
			created_at   INTEGER NOT NULL,
			updated_at   INTEGER NOT NULL,
			revision     INTEGER NOT NULL CHECK (revision BETWEEN %[2]d AND %[3]d)
		)`, firstExactInteger, firstExactInteger, exactint.Maximum, storedFalse, storedTrue),
		`CREATE INDEX IF NOT EXISTS idx_projects_catalog
			ON projects(` + projectCatalogOrder + `)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_archived_catalog
			ON projects(archived, ` + projectCatalogOrder + `)`,
		`CREATE TABLE IF NOT EXISTS workspace_roots(
            id TEXT PRIMARY KEY CHECK(length(id)>0),
            path TEXT NOT NULL CHECK(length(path)>0),
            path_search TEXT NOT NULL CHECK(length(path_search)>0)
        )`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS sessions (
            history_id TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
            inherited_through INTEGER NOT NULL DEFAULT 0 CHECK(inherited_through>=0),
            plan_only INTEGER NOT NULL DEFAULT 0 CHECK(plan_only IN (0,1)),
            plan_mode_version TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
			id          TEXT    PRIMARY KEY,
			title       TEXT    NOT NULL,
			title_search TEXT    NOT NULL,
			workspace_id TEXT REFERENCES workspace_roots(id),
			project_id  TEXT    REFERENCES projects(id),
			parent_id   TEXT    NOT NULL DEFAULT '',
			created_at  INTEGER NOT NULL,
			updated_at  INTEGER NOT NULL,
			defaults_version TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))) CHECK(length(defaults_version)>0),
            max_model_calls INTEGER NOT NULL DEFAULT 0 CHECK(max_model_calls BETWEEN 0 AND %[3]d),
            provider    TEXT    NOT NULL,
			model       TEXT    NOT NULL CHECK ((model = '') = (provider = '')),
			reasoning_effort TEXT NOT NULL DEFAULT '',
			isolated    INTEGER NOT NULL DEFAULT %[4]d CHECK (isolated IN (%[4]d, %[5]d)),
			revision    INTEGER NOT NULL DEFAULT %[1]d CHECK (revision BETWEEN %[2]d AND %[3]d)
		)`, firstExactInteger, firstExactInteger, exactint.Maximum, storedFalse, storedTrue),
		`CREATE TABLE IF NOT EXISTS session_preferences (
            version INTEGER PRIMARY KEY AUTOINCREMENT,
            session_id TEXT NOT NULL UNIQUE REFERENCES sessions(id) ON DELETE CASCADE,
            favorite INTEGER NOT NULL DEFAULT 0 CHECK(favorite IN (0,1))
        )`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_parent
			ON sessions(parent_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_project_catalog
			ON sessions(project_id) WHERE project_id IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_workspace_catalog
			ON sessions(workspace_id)`,
		// The partial unique index is the durable one-non-terminal-root-tree-per-Session
		// guarantee. Open interrupts live in the interrupts table because two copies of
		// one park would be two answers. The admission INSERT is the capabilities column's
		// only writer, which keeps it frozen by construction.
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS runs (
			seq                INTEGER PRIMARY KEY AUTOINCREMENT,
			run_id             TEXT    NOT NULL UNIQUE,
			session_id         TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			spawned_by_item_id TEXT    CHECK (spawned_by_item_id != ''),
			parent_run_id      TEXT    CHECK (parent_run_id != '' AND parent_run_id != run_id),
			root_run_id        TEXT    NOT NULL CHECK (root_run_id != ''),
			state              TEXT    GENERATED ALWAYS AS (
				CASE
					WHEN ending IS NOT NULL THEN '%[3]s'
					WHEN active_segment_id != '' THEN '%[1]s'
					ELSE '%[2]s'
				END
			) VIRTUAL,
			active_segment_id  TEXT    NOT NULL DEFAULT '',
			commit_segment_id  TEXT    NOT NULL DEFAULT '',
			commit_id          TEXT    NOT NULL DEFAULT '',
			`+runEnding.Definition()+`,
			outcome            TEXT    GENERATED ALWAYS AS (COALESCE(json_extract(ending, '$.outcome'), '')) STORED NOT NULL,
			provider           TEXT    NOT NULL DEFAULT '',
			model              TEXT    NOT NULL DEFAULT '',
			reasoning_effort   TEXT    NOT NULL DEFAULT '',
			goal_incarnation_id      TEXT    NOT NULL DEFAULT '',
			active_duration_ns INTEGER NOT NULL DEFAULT 0 CHECK (active_duration_ns >= 0),
			`+importedUsage.Definition()+`,
			`+runCapabilities.Definition()+`,
			max_model_calls    INTEGER NOT NULL DEFAULT 0 CHECK (max_model_calls >= 0),
			`+runGeneration.Definition()+`,
			`+runCompaction.Definition()+`,
			message_mark       INTEGER CHECK (message_mark IS NULL OR message_mark >= 0),
			created_at         INTEGER NOT NULL,
			updated_at         INTEGER NOT NULL CHECK (updated_at >= created_at),
			UNIQUE (run_id, session_id),
			CHECK ((parent_run_id IS NULL) = (spawned_by_item_id IS NULL)),
			CHECK ((parent_run_id IS NULL) = (root_run_id = run_id)),
			CHECK (parent_run_id IS NULL OR goal_incarnation_id = ''),
			CHECK (parent_run_id IS NULL OR message_mark IS NULL),
			CHECK (parent_run_id IS NULL OR max_model_calls = 0),
			CHECK (compaction IS NULL OR (parent_run_id IS NULL AND goal_incarnation_id = '')),
			CHECK (ending IS NULL OR active_segment_id = ''),
			CHECK (ending IS NOT NULL OR imported_usage IS NULL),
			CHECK (
				(commit_segment_id = '' AND commit_id = '') OR
				(commit_id != '' AND (
					(commit_segment_id != '' AND state = '%[1]s' AND active_segment_id = commit_segment_id) OR
					state = '%[2]s' OR
					(commit_segment_id != '' AND state = '%[3]s')
				))
			)
		)`,
			string(run.Running),
			string(run.Waiting),
			string(run.Finished),
		),
		`CREATE TABLE IF NOT EXISTS execution_log (
			run_id TEXT NOT NULL REFERENCES runs(run_id) ON DELETE CASCADE,
			position INTEGER NOT NULL,
			epoch INTEGER NOT NULL,
			kind TEXT NOT NULL,
			body TEXT NOT NULL,
			commit_id TEXT NOT NULL,
			PRIMARY KEY (run_id, position)
		)`,
		`CREATE TABLE IF NOT EXISTS executor_checkpoints (
			run_id TEXT PRIMARY KEY REFERENCES runs(run_id) ON DELETE CASCADE,
			build_id TEXT NOT NULL,
			payload BLOB NOT NULL
		)`,
		// Admission outlives session history. Freeze settlement only when the live owner is removed.
		`CREATE TRIGGER IF NOT EXISTS retain_background_settlement BEFORE DELETE ON runs
			WHEN EXISTS (SELECT 1 FROM project_background_runs WHERE run_id=OLD.run_id AND retired_ending IS NULL)
			BEGIN
				SELECT RAISE(ABORT, 'a background Run cannot be removed before it ends') WHERE OLD.ending IS NULL;
				UPDATE project_background_runs SET retired_ending=OLD.ending WHERE run_id=OLD.run_id;
			END`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ` + activeRootIndex + `
			ON runs(session_id) WHERE ` + activeRootRunPredicate,
		`CREATE INDEX IF NOT EXISTS idx_runs_session_non_terminal
			ON runs(session_id, state) WHERE ` + nonTerminalRunPredicate,
		`CREATE INDEX IF NOT EXISTS idx_runs_session
			ON runs(session_id, seq DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_session_activity
			ON runs(session_id, updated_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_session_recent_root
			ON runs(session_id, seq DESC) WHERE ` + rootRunPredicate,
		`CREATE INDEX IF NOT EXISTS idx_runs_root
			ON runs(root_run_id)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_parent
			ON runs(parent_run_id, spawned_by_item_id) WHERE parent_run_id IS NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_runs_commit
			ON runs(commit_id) WHERE commit_id != ''`,
		// Admission order survives clock changes. Retiring the history clears
		// the exchange but leaves the charge in the ledger.
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS model_calls (
			seq INTEGER PRIMARY KEY,
			id TEXT NOT NULL UNIQUE,
			kind TEXT NOT NULL CHECK (%[1]s),
			use TEXT NOT NULL CHECK (%[2]s),
			origin TEXT NOT NULL,
			provider TEXT NOT NULL,
			model TEXT NOT NULL,
			reasoning_effort TEXT NOT NULL,
			session_id TEXT,
			run_id TEXT,
			project_id TEXT,
			started_at INTEGER NOT NULL,
			state TEXT NOT NULL CHECK (%[3]s),
			finished_at INTEGER,
			first_output_ns INTEGER CHECK (first_output_ns IS NULL OR (first_output_ns >= 0 AND finished_at IS NOT NULL)),
			served_model TEXT NOT NULL DEFAULT '',
			input_tokens INTEGER CHECK (input_tokens >= 0),
			output_tokens INTEGER CHECK (output_tokens >= 0),
			reasoning_tokens INTEGER CHECK (reasoning_tokens BETWEEN 0 AND output_tokens),
			cache_read_tokens INTEGER CHECK (cache_read_tokens BETWEEN 0 AND input_tokens),
			cache_write_tokens INTEGER CHECK (cache_write_tokens BETWEEN 0 AND input_tokens - COALESCE(cache_read_tokens, 0)),
			cost_nano_usd INTEGER CHECK (cost_nano_usd >= 0),
			request TEXT CHECK (json_valid(request)),
			response TEXT CHECK (response IS NULL OR (json_valid(response) AND %[4]s)),
			failure TEXT NOT NULL DEFAULT '',
			CHECK (session_id IS NOT NULL OR (run_id IS NULL AND request IS NULL)),
			CHECK (request IS NOT NULL OR (response IS NULL AND failure = '')),
			CHECK (input_tokens IS NULL OR %[4]s),
			CHECK ((input_tokens IS NULL) = (output_tokens IS NULL)),
			CHECK (input_tokens IS NOT NULL OR COALESCE(reasoning_tokens, cache_read_tokens, cache_write_tokens, cost_nano_usd) IS NULL),
			CHECK ((state = '%[5]s') = (finished_at IS NULL)),
			CHECK (finished_at IS NULL OR finished_at >= started_at)
		)`, oneOf("kind", modelcall.Kind("").Values()...), oneOf("use", flamemodel.Interaction, flamemodel.Utility, flamemodel.Independent),
			oneOf("state", modelcall.State("").Values()...), oneOf("state", modelcall.Completed, modelcall.Failed), modelcall.Started),
		`CREATE INDEX IF NOT EXISTS idx_model_calls_run ON model_calls(run_id) WHERE run_id IS NOT NULL AND request IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_model_calls_session ON model_calls(session_id, started_at)`,
		`CREATE INDEX IF NOT EXISTS idx_model_calls_time ON model_calls(started_at)`,
		`CREATE INDEX IF NOT EXISTS idx_model_calls_open ON model_calls(run_id) WHERE finished_at IS NULL`,
		`CREATE VIEW IF NOT EXISTS visible_model_calls AS SELECT * FROM model_calls WHERE request IS NOT NULL`,
		`CREATE TRIGGER IF NOT EXISTS retire_run_exchanges BEFORE DELETE ON runs BEGIN ` +
			retireExchange + ` WHERE run_id=OLD.run_id AND request IS NOT NULL; END`,
		`CREATE TRIGGER IF NOT EXISTS retire_session_exchanges BEFORE DELETE ON sessions BEGIN ` +
			retireSessionExchanges + ` END`,
		`CREATE TRIGGER IF NOT EXISTS retire_replaced_exchanges AFTER UPDATE OF history_id ON sessions
			WHEN OLD.history_id <> NEW.history_id BEGIN ` + retireSessionExchanges + ` END`,
		pluginToolCallersSchema(),
		`CREATE TRIGGER IF NOT EXISTS immutable_plugin_tool_caller BEFORE UPDATE ON plugin_tool_callers BEGIN SELECT RAISE(ABORT,'the caller of a plugin Tool is immutable'); END`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS tool_invocations (
			call_id     TEXT    NOT NULL,
			source_call_id TEXT NOT NULL CHECK (source_call_id != ''),
			effect      TEXT    NOT NULL CHECK (effect IN ('%[4]s', '%[5]s', '%[6]s')),
			item_id     TEXT    NOT NULL,
			session_id  TEXT    NOT NULL,
			run_id      TEXT    NOT NULL,
			segment_id  TEXT    NOT NULL,
			state       TEXT    NOT NULL,
			started_at  INTEGER,
			finished_at INTEGER,
			result_digest TEXT,
			`+modelResult.OrNull().Definition()+`,
			source_message_seq INTEGER REFERENCES messages(seq) ON DELETE SET NULL,
			FOREIGN KEY (run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE,
			CHECK (state IN ('%[1]s', '%[2]s', '%[3]s', '%[7]s')),
			CHECK (
				(state IN ('%[2]s', '%[7]s') AND result_digest IS NOT NULL AND result_digest != '' AND model_result IS NOT NULL) OR
				(state NOT IN ('%[2]s', '%[7]s') AND result_digest IS NULL AND model_result IS NULL AND source_message_seq IS NULL)
			),
			CHECK (
				(state = '%[1]s' AND started_at IS NOT NULL AND finished_at IS NULL) OR
				(state = '%[7]s' AND started_at IS NULL AND finished_at IS NOT NULL) OR
				(state NOT IN ('%[1]s', '%[7]s') AND started_at IS NOT NULL AND finished_at IS NOT NULL AND finished_at >= started_at)
			),
			PRIMARY KEY (call_id, segment_id),
			UNIQUE (item_id, segment_id)
		)`,
			string(runs.ToolInvocationStarted),
			string(runs.ToolInvocationCompleted),
			string(runs.ToolInvocationIncomplete),
			string(toolcontract.EffectUnsafe), string(toolcontract.EffectIdempotent), string(toolcontract.EffectSafe),
			string(runs.ToolInvocationRefused),
		),
		`CREATE INDEX IF NOT EXISTS idx_tool_invocations_session
			ON tool_invocations(session_id, state, item_id)`,
		`CREATE INDEX IF NOT EXISTS idx_tool_invocations_run
			ON tool_invocations(run_id, segment_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_tool_invocations_result
			ON tool_invocations(call_id) WHERE result_digest IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_tool_invocations_message
			ON tool_invocations(source_message_seq) WHERE source_message_seq IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS interrupts (
			version TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
			` + pendingSet.Definition() + `,
			root_run_id TEXT GENERATED ALWAYS AS (` + pendingRootRunSQL + `) STORED NOT NULL UNIQUE REFERENCES runs(run_id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS request_previews (
            id TEXT PRIMARY KEY,
            root_run_id TEXT NOT NULL REFERENCES interrupts(root_run_id) ON DELETE CASCADE,
            item_id TEXT NOT NULL REFERENCES history_items(item_id) ON DELETE CASCADE,
            expires_at INTEGER NOT NULL,
            ` + previewedProposal.Definition() + `
        )`,
		`CREATE INDEX IF NOT EXISTS idx_request_previews_expiry ON request_previews(expires_at)`,
		`CREATE TABLE IF NOT EXISTS accepted_continuations (
			` + pendingSet.Definition() + `,
			root_run_id TEXT GENERATED ALWAYS AS (` + pendingRootRunSQL + `) STORED NOT NULL UNIQUE,
			session_id  TEXT NOT NULL,
			` + acceptedSegments.Definition() + `,
			input_item_id TEXT NOT NULL,
			canceled_run_id TEXT CHECK (canceled_run_id IS NULL OR input_item_id = ''),
			FOREIGN KEY (root_run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE,
			FOREIGN KEY (canceled_run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS history_operations (
 operation_id TEXT PRIMARY KEY,
 session_id TEXT NOT NULL,
 prior_history TEXT NOT NULL,
 installed_history TEXT NOT NULL,
 files INTEGER NOT NULL CHECK(files IN (0,1)),
 state TEXT NOT NULL,
 updated_at INTEGER NOT NULL
 )`,
		`CREATE TABLE IF NOT EXISTS pending_workspace_mutations (
 operation_id TEXT NOT NULL UNIQUE REFERENCES history_operations(operation_id),
 principal TEXT NOT NULL,
 before_tree TEXT NOT NULL,
 target_tree TEXT NOT NULL,
			session_id     TEXT    PRIMARY KEY REFERENCES sessions(id) ON DELETE RESTRICT,
			workspace_id   TEXT    NOT NULL REFERENCES workspace_roots(id),
			to_run_id      TEXT    NOT NULL,
			opening_item_id TEXT   NOT NULL,
			restore_history INTEGER NOT NULL CHECK (restore_history IN (0,1)),
			receipt_key    TEXT    NOT NULL UNIQUE REFERENCES idempotency_records(key) ON DELETE RESTRICT,
			FOREIGN KEY (to_run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE RESTRICT
		)`,
		`CREATE TABLE IF NOT EXISTS pending_skill_move (
			id                INTEGER PRIMARY KEY CHECK (id = 1),
			name              TEXT NOT NULL,
			destination       TEXT NOT NULL,
			root_id           TEXT NOT NULL CHECK (length(root_id) > 0),
			directory_id      TEXT NOT NULL CHECK (length(directory_id) > 0),
			document_revision TEXT NOT NULL CHECK (length(document_revision) > 0),
			prepared_result   BLOB NOT NULL CHECK (length(prepared_result) > 0),
			receipt_key       TEXT NOT NULL REFERENCES idempotency_records(key) ON DELETE RESTRICT
		)`,
		`CREATE TABLE IF NOT EXISTS committed_session_resource_retirements (
			retirement_id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL UNIQUE
		)`,
		`CREATE TABLE IF NOT EXISTS session_inputs (
            seq INTEGER PRIMARY KEY AUTOINCREMENT,
            item_id TEXT NOT NULL UNIQUE,
            session_id TEXT NOT NULL,
            run_id TEXT NOT NULL,
            origin TEXT NOT NULL,
            accepted_at INTEGER NOT NULL,
            ` + inputBlocks.Definition() + `,
            archived_observation TEXT CHECK (` + oneOf("archived_observation", sessions.InputDispatched, sessions.InputIncluded) + `),
            applied_call_id TEXT,
            CHECK (archived_observation IS NULL OR applied_call_id IS NULL),
            FOREIGN KEY (run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE
        )`,
		`CREATE INDEX IF NOT EXISTS idx_session_inputs ON session_inputs(session_id, seq)`,
		`CREATE INDEX IF NOT EXISTS idx_inputs_run ON session_inputs(run_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_run_opening ON session_inputs(run_id) WHERE origin='` + string(transcript.UserInputOpening) + `'`,
		`CREATE INDEX IF NOT EXISTS idx_input_call ON session_inputs(applied_call_id) WHERE applied_call_id IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS input_media (
            item_id TEXT NOT NULL REFERENCES session_inputs(item_id) ON DELETE CASCADE,
            part INTEGER NOT NULL CHECK(part>=0),
            data BLOB NOT NULL,
            PRIMARY KEY (item_id,part)
        )`,
		`CREATE TABLE IF NOT EXISTS history_items (
            revision INTEGER NOT NULL DEFAULT 1,
			seq         INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id  TEXT    NOT NULL,
			run_id      TEXT    NOT NULL,
			item_id     TEXT    NOT NULL UNIQUE,
			occurred_at INTEGER NOT NULL,
			kind        TEXT    GENERATED ALWAYS AS (json_extract(payload, '$.kind')) STORED NOT NULL,
			status      TEXT    GENERATED ALWAYS AS (json_extract(payload, '$.status')) STORED NOT NULL,
			tool_finished_at INTEGER GENERATED ALWAYS AS (json_extract(payload, '$.finishedAt')) VIRTUAL,
			` + itemPayload.Definition() + `,
			UNIQUE (item_id, session_id),
			FOREIGN KEY (run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_history_items_session
			ON history_items(session_id, seq)`,
		`CREATE INDEX IF NOT EXISTS idx_history_items_run
			ON history_items(run_id, seq)`,
		`CREATE INDEX IF NOT EXISTS idx_history_items_active
            ON history_items(run_id, seq) WHERE ` + activeItemCandidates,
		`CREATE INDEX IF NOT EXISTS idx_history_items_compaction
            ON history_items(session_id, seq) WHERE ` + compacted,
		`CREATE INDEX IF NOT EXISTS idx_history_items_tool_results
			ON history_items(` + recordedTool + `, tool_finished_at, item_id) WHERE ` + completedToolResult,
		`CREATE INDEX IF NOT EXISTS idx_history_items_unknown_outcome
			ON history_items(session_id, seq) WHERE ` + unknownOutcome,
		`CREATE TABLE IF NOT EXISTS providers (
			id        TEXT PRIMARY KEY,
			enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
			revision TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
			api_key   TEXT CHECK (api_key IS NULL OR length(api_key) > 0),
            credential_ref TEXT CHECK (credential_ref IS NULL OR (api_key IS NULL AND length(credential_ref)>0)),
			base_url  TEXT CHECK (base_url IS NULL OR length(base_url) > 0)
		)`,
		`CREATE TABLE IF NOT EXISTS utility_role (
			id        INTEGER PRIMARY KEY CHECK (id = 1),
			version TEXT NOT NULL,
			provider  TEXT NOT NULL DEFAULT '',
			model     TEXT NOT NULL DEFAULT '',
			reasoning_effort TEXT NOT NULL DEFAULT ''
		)`,
		pluginReleasesSchema(),
		`CREATE TRIGGER IF NOT EXISTS immutable_plugin_release BEFORE UPDATE ON plugin_releases
            BEGIN SELECT RAISE(ABORT,'admitted release is immutable'); END`,
		pluginInstallationsSchema(),
		`CREATE TABLE IF NOT EXISTS plugin_compositions (
            reference TEXT PRIMARY KEY,
            revision TEXT NOT NULL CHECK(revision <> ''),
            ` + compositionMembers.Definition() + `
        )`,
		`CREATE TABLE IF NOT EXISTS plugin_provider_selections (
            role TEXT PRIMARY KEY CHECK(length(role) BETWEEN 1 AND 256),
            revision TEXT NOT NULL CHECK(revision <> ''),
            ` + providerChoice.Definition() + `
        )`,
		`CREATE TABLE IF NOT EXISTS run_maintenance (
			seq INTEGER PRIMARY KEY,
			run_id TEXT NOT NULL UNIQUE REFERENCES runs(run_id) ON DELETE CASCADE
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plugin_commands (
			id TEXT NOT NULL PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 256),
			phase TEXT NOT NULL CHECK (phase IN ('%[1]s','%[2]s','%[3]s','%[4]s')),
			`+commandRecord.Definition()+`,
			retired_at INTEGER,
			CHECK ((record IS NULL) = (phase='%[4]s')),
			CHECK (record IS NULL OR record ->> '$.invocation.id' = id),
			CHECK ((retired_at IS NOT NULL) = (phase='%[4]s'))
		)`, plugin.CommandDispatched, plugin.CommandSucceeded, plugin.CommandFailed, plugin.CommandRetired),
		`CREATE TRIGGER IF NOT EXISTS immutable_plugin_command BEFORE UPDATE OF id,record,retired_at ON plugin_commands
			BEGIN SELECT RAISE(ABORT,'command record is immutable'); END`,
		fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS plugin_command_phase BEFORE UPDATE OF phase ON plugin_commands
			WHEN NEW.phase<>OLD.phase AND OLD.phase<>'%s'
			BEGIN SELECT RAISE(ABORT,'command already ended'); END`, plugin.CommandDispatched),
		`CREATE TABLE IF NOT EXISTS plugin_installation_values (
            installation_id TEXT NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
            input_id TEXT NOT NULL CHECK (length(input_id) > 0),
            value TEXT NOT NULL,
            PRIMARY KEY (installation_id, input_id)
        )`,
		`CREATE TABLE IF NOT EXISTS plugin_installation_disabled_skills (
            installation_id TEXT NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
            name TEXT NOT NULL CHECK (length(name) > 0),
            PRIMARY KEY (installation_id, name)
        )`,
		// A server is here as long as a launch grant names it.
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_servers (name TEXT PRIMARY KEY NOT NULL CHECK (%s))`, serverNameCheck()),
		`CREATE TABLE IF NOT EXISTS pending_mcp_directory_changes (
			` + directoryIntent.Definition() + `,
			invocation TEXT GENERATED ALWAYS AS (json_extract(intent, '$.invocation.id')) STORED NOT NULL UNIQUE,
			connector TEXT GENERATED ALWAYS AS (json_extract(intent, '$.connector.installation')) STORED NOT NULL,
			name TEXT GENERATED ALWAYS AS (json_extract(intent, '$.change.name')) STORED NOT NULL,
			receipt_key TEXT NOT NULL UNIQUE REFERENCES idempotency_records(key) ON DELETE RESTRICT,
			UNIQUE(connector,name)
		)`,
		`CREATE TABLE IF NOT EXISTS pending_mcp_authorization_starts (
			` + authorizationIntent.Definition() + `,
			invocation TEXT GENERATED ALWAYS AS (json_extract(intent, '$.invocation.id')) STORED NOT NULL UNIQUE,
			connector TEXT GENERATED ALWAYS AS (json_extract(intent, '$.connector.installation')) STORED NOT NULL,
			epoch TEXT GENERATED ALWAYS AS (json_extract(intent, '$.start.epoch')) STORED NOT NULL,
			name TEXT GENERATED ALWAYS AS (json_extract(intent, '$.start.name')) STORED NOT NULL,
			receipt_key TEXT NOT NULL UNIQUE REFERENCES idempotency_records(key) ON DELETE RESTRICT,
			UNIQUE(connector,epoch,name)
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_authorization_routes (
			attempt TEXT PRIMARY KEY,
			`+authorizingConnector.Definition()+`,
			name TEXT NOT NULL CHECK (%s),
			epoch TEXT NOT NULL CHECK (length(epoch) > 0)
		)`, serverNameCheck()),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS pending_mcp_authorization_finishes (
			attempt TEXT PRIMARY KEY REFERENCES mcp_authorization_routes(attempt) ON DELETE RESTRICT,
			outcome TEXT NOT NULL CHECK (outcome IN ('%s', '%s', '%s','%s','%s')),
			`+storedInvocation.Definition()+`
		)`, mcpconnector.Succeeded, mcpconnector.Failed, mcpconnector.Canceled, mcpconnector.Denied, mcpconnector.Expired),
		`CREATE TABLE IF NOT EXISTS mcp_launch_grants (
			grant_id TEXT NOT NULL PRIMARY KEY,
			connector TEXT NOT NULL,
			server TEXT NOT NULL REFERENCES mcp_servers(name),
			` + grantedLaunch.Definition() + `,
			proposal TEXT UNIQUE REFERENCES pending_mcp_directory_changes(invocation) ON DELETE RESTRICT
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_active_launch_grant
			ON mcp_launch_grants(connector,server) WHERE proposal IS NULL`,
		// Only the connector's own directory can settle these records.
		`CREATE TRIGGER IF NOT EXISTS retire_uninstalled_mcp_connector
			AFTER DELETE ON plugin_installations
			BEGIN
				DELETE FROM mcp_launch_grants WHERE connector=OLD.id;
				DELETE FROM pending_mcp_directory_changes WHERE connector=OLD.id;
				DELETE FROM pending_mcp_authorization_starts WHERE connector=OLD.id;
				DELETE FROM pending_mcp_authorization_finishes WHERE attempt IN (
					SELECT attempt FROM mcp_authorization_routes WHERE json_extract(connector, '$.installation')=OLD.id);
				DELETE FROM mcp_authorization_routes WHERE json_extract(connector, '$.installation')=OLD.id;
			END`,
		`CREATE TRIGGER IF NOT EXISTS retire_ungranted_mcp_server
			AFTER DELETE ON mcp_launch_grants
			WHEN NOT EXISTS (SELECT 1 FROM mcp_launch_grants WHERE server=OLD.server)
			BEGIN DELETE FROM mcp_servers WHERE name=OLD.server; END`,
		disabledToolsSchema(),
		mcpOAuthExchangeClaimsSchema(),
		mcpOAuthSessionsSchema(),
		`CREATE TABLE IF NOT EXISTS messages (
			seq        INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			tool_call_count INTEGER NOT NULL CHECK (tool_call_count >= 0),
			` + storedMessage.Definition() + `
		)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_session
			ON messages(session_id, seq)`,
		`CREATE TABLE IF NOT EXISTS plan_documents (
			digest TEXT PRIMARY KEY NOT NULL,
			` + planContent.Definition() + `
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plan_revisions (
            session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
            history_id TEXT NOT NULL,
            document TEXT REFERENCES plan_documents(digest),
            revision INTEGER NOT NULL CHECK (revision BETWEEN %d AND %d),
            updated_at INTEGER NOT NULL,
            PRIMARY KEY (session_id, revision)
        )`, firstExactInteger, exactint.Maximum),
		`CREATE VIEW IF NOT EXISTS session_plans AS
          SELECT p.* FROM plan_revisions p JOIN sessions s ON p.session_id=s.id AND p.history_id=s.history_id
           WHERE p.revision=(SELECT MAX(revision) FROM plan_revisions WHERE session_id=p.session_id)`,
		approvalDefaultModeSchema(),
		`INSERT OR IGNORE INTO approval_policy(id) VALUES (1)`,
		`CREATE TABLE IF NOT EXISTS plan_boundaries (
			run_id TEXT PRIMARY KEY REFERENCES runs(run_id) ON DELETE CASCADE,
			document TEXT REFERENCES plan_documents(digest)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_plan_revisions_document ON plan_revisions(document)`,
		`CREATE INDEX IF NOT EXISTS idx_plan_boundaries_document ON plan_boundaries(document)`,
		discardUnreferencedPlan("plan_revisions"),
		discardUnreferencedPlan("plan_boundaries"),
		`CREATE TABLE IF NOT EXISTS goal_run_receipts (
			run_id TEXT PRIMARY KEY REFERENCES runs(run_id) ON DELETE CASCADE,
			parked_segment_id TEXT NOT NULL,
			parked_at INTEGER,
			expected_revision INTEGER NOT NULL CHECK(expected_revision>0),
			CHECK ((parked_segment_id <> '') = (parked_at IS NOT NULL))
		)`,
		`CREATE TABLE IF NOT EXISTS goal_endings (
 seq INTEGER PRIMARY KEY,
 session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
 incarnation_id TEXT NOT NULL UNIQUE,
 ` + goalAuthor.Definition() + `,
 ended_at INTEGER NOT NULL,
 cause TEXT NOT NULL CHECK(cause IN ('fulfilled','revised','cleared'))
 )`,
		`CREATE INDEX IF NOT EXISTS idx_goal_ends ON goal_endings(session_id,seq DESC)`,
		`CREATE TABLE IF NOT EXISTS goals (
			session_id TEXT    PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
			objective  TEXT    NOT NULL,
			status     TEXT    NOT NULL,
			reason_code   TEXT    NOT NULL DEFAULT '',
			reason_detail TEXT    NOT NULL DEFAULT '',
			provider   TEXT    NOT NULL DEFAULT '',
			model      TEXT    NOT NULL DEFAULT '',
			reasoning_effort TEXT NOT NULL DEFAULT '',
			` + runCapabilities.Definition() + `,
			` + goalAuthor.Definition() + `,
 max_model_calls INTEGER NOT NULL DEFAULT 0 CHECK(max_model_calls>=0),
 incarnation_id   TEXT    NOT NULL CHECK (incarnation_id <> ''),
			revision   INTEGER NOT NULL CHECK (revision > 0),
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		approvalRulesSchema(),
		`CREATE INDEX IF NOT EXISTS idx_approval_rules_scope
			ON approval_rules(scope, scope_key)`,
		// Retain a revision after revocation so stale confirmations cannot restore a grant.
		`CREATE TABLE IF NOT EXISTS hook_grants (
			repository_id TEXT PRIMARY KEY,
            revision TEXT NOT NULL,
            configuration TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS runtime_identity (
			id                    INTEGER PRIMARY KEY CHECK (id = 1),
			store_id TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))) CHECK(length(store_id)=32),
      generation TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))) CHECK(length(generation)=32),
      action_key BLOB NOT NULL DEFAULT (randomblob(32)) CHECK(length(action_key)=32)
    )`,
		`INSERT OR IGNORE INTO runtime_identity(id) VALUES (1)`,
		`CREATE TABLE IF NOT EXISTS staged_content (
			ref TEXT PRIMARY KEY NOT NULL,
			session_id TEXT REFERENCES sessions(id) ON DELETE CASCADE,
			principal TEXT NOT NULL,
			purpose TEXT NOT NULL,
			media_type TEXT NOT NULL,
			name TEXT NOT NULL,
			sha256 TEXT NOT NULL,
			expires_at INTEGER NOT NULL,
			data BLOB NOT NULL
		)`,
		// The quota query reads sizes and expiry without visiting the blob pages.
		`CREATE INDEX IF NOT EXISTS idx_staged_content_expiry ON staged_content(expires_at, length(data))`,
		`CREATE INDEX IF NOT EXISTS idx_staged_content_session ON staged_content(session_id) WHERE session_id IS NOT NULL`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS idempotency_records (
			key          TEXT PRIMARY KEY,
			kind         TEXT NOT NULL CHECK (kind IN ('%[1]s','%[2]s','%[3]s','%[9]s','%[10]s')),
			fingerprint  TEXT NOT NULL,
			method       TEXT NOT NULL,
			request_id   TEXT NOT NULL,
			decided_at   INTEGER NOT NULL,
			settlement_owner TEXT NOT NULL DEFAULT 'local' CHECK(settlement_owner IN ('local','plan','process','workflow')),
			plugin_id    TEXT UNIQUE REFERENCES plugin_commands(id),
			payload      BLOB,
			expires_at   INTEGER,
			operation    TEXT,
			session_id   TEXT,
			run_id       TEXT,
			segment_id   TEXT,
			user_item_id TEXT,
			admitted_history_id TEXT,
			cancel_reason TEXT,
			material_run_id TEXT REFERENCES runs(run_id) ON DELETE SET NULL,
			CHECK ((kind = '%[9]s') = (plugin_id IS NOT NULL)),
			CHECK ((kind = '%[3]s') = (admitted_history_id IS NOT NULL)),
			CHECK ((operation IS '%[8]s') = (cancel_reason IS NOT NULL)),
			CHECK (material_run_id IS NULL OR material_run_id = run_id),
			CHECK (
				(kind IN ('%[1]s','%[2]s')
					AND payload IS NOT NULL AND expires_at IS NOT NULL
					AND operation IS NULL AND session_id IS NULL AND run_id IS NULL
					AND segment_id IS NULL AND user_item_id IS NULL AND material_run_id IS NULL)
				OR (kind = '%[9]s' AND payload IS NULL AND expires_at IS NULL AND operation IS NULL AND run_id IS NULL AND material_run_id IS NULL)
				OR (kind = '%[10]s' AND payload IS NULL AND expires_at IS NULL AND material_run_id IS NULL
					AND operation IS NULL AND run_id IS NULL AND session_id IS NULL)
				OR (kind = '%[3]s'
					AND payload IS NULL AND expires_at IS NULL
					AND operation IN ('%[4]s','%[5]s','%[6]s','%[7]s','%[8]s','%[11]s') AND session_id IS NOT NULL AND run_id IS NOT NULL
					AND segment_id IS NOT NULL AND user_item_id IS NOT NULL)
			)
		)`, idempotencyPendingResponse, idempotencyResponse, idempotencyRunAcceptance,
			runs.CommandStartOpening, runs.CommandResumeOpening, runs.CommandSteerInput, runs.CommandGoalRoundOpening, runs.CommandCancellation,
			idempotencyPlugin, idempotencyExpired, runs.CommandCompactionOpening),
		`CREATE INDEX IF NOT EXISTS idx_idempotency_records_expires_at
			ON idempotency_records(expires_at) WHERE expires_at IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_idempotency_records_material_run
			ON idempotency_records(material_run_id) WHERE material_run_id IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS pending_worktree_forks (
			checkout_id   TEXT PRIMARY KEY,
			checkout_path TEXT NOT NULL,
			source_id     TEXT NOT NULL REFERENCES workspace_roots(id),
			repository    TEXT NOT NULL,
			base          TEXT NOT NULL,
			patch         TEXT NOT NULL,
			writer_id     TEXT NOT NULL UNIQUE,
			receipt_key   TEXT NOT NULL UNIQUE REFERENCES idempotency_records(key),
			` + stagedFork.Definition() + `
		)`,
		`CREATE TABLE IF NOT EXISTS embedding_role (
			id        INTEGER PRIMARY KEY CHECK (id = 1),
			version TEXT NOT NULL,
			provider  TEXT NOT NULL DEFAULT '',
			model     TEXT NOT NULL DEFAULT '',
			reasoning_effort TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS tool_result_blobs (
			item_id     TEXT    PRIMARY KEY NOT NULL,
			session_id  TEXT    NOT NULL,
			id          TEXT    NOT NULL,
			model_only  INTEGER NOT NULL CHECK (model_only IN (0, 1)),
			body        TEXT    NOT NULL CHECK (length(CAST(body AS BLOB)) > 0),
			created_at_ns INTEGER NOT NULL,
			UNIQUE (session_id, id),
			FOREIGN KEY (item_id, session_id) REFERENCES history_items(item_id, session_id) ON DELETE CASCADE
		)`,
		checkpointPluginsSchema(),
		`CREATE INDEX IF NOT EXISTS idx_executor_checkpoint_plugin_installation
			ON executor_checkpoint_plugins(installation_id)`,
		// Only a live root settles inputs and queues maintenance. Restoring a
		// finished Run inserts its history without repeating those effects.
		// Keep the log until the final publication is reconciled.
		`CREATE TRIGGER IF NOT EXISTS settle_root_run AFTER UPDATE OF ending ON runs
			WHEN NEW.parent_run_id IS NULL AND OLD.ending IS NULL AND NEW.ending IS NOT NULL BEGIN
				DELETE FROM executor_checkpoints WHERE run_id=NEW.run_id;
				DELETE FROM interrupts WHERE root_run_id=NEW.run_id;
				DELETE FROM accepted_continuations WHERE root_run_id=NEW.run_id;
				UPDATE history_items SET revision=revision+1 WHERE item_id IN
					(SELECT i.item_id FROM session_inputs i WHERE i.run_id=NEW.run_id AND NOT EXISTS
					 (SELECT 1 FROM model_calls m WHERE m.id=i.applied_call_id AND m.run_id=i.run_id AND m.response IS NOT NULL));
				INSERT INTO run_maintenance(run_id)
					SELECT NEW.run_id WHERE NEW.outcome='` + string(runoutcome.Completed) + `';
			END`,
		// A retained item keeps its annotations across rollbacks. Reusing an
		// archived ID must never resurrect a deleted item's observations.
		`CREATE TABLE IF NOT EXISTS session_annotations (
			command_id TEXT PRIMARY KEY NOT NULL,
			installation TEXT NOT NULL, release TEXT NOT NULL, contribution TEXT NOT NULL, contract TEXT NOT NULL,
			session_id TEXT NOT NULL, run_id TEXT NOT NULL, item_id TEXT NOT NULL,
            history_id TEXT NOT NULL, digest TEXT NOT NULL, contract_digest TEXT NOT NULL,
            ` + annotatingComponent.Definition() + `, supersedes_id TEXT UNIQUE REFERENCES session_annotations(command_id),
            ` + annotatedPosition.Definition() + `,
            ` + annotationContent.Definition() + `,
			created_at_ns INTEGER NOT NULL,
			FOREIGN KEY (item_id,session_id) REFERENCES history_items(item_id,session_id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_session_annotations_session ON session_annotations(session_id)`,
		`CREATE INDEX IF NOT EXISTS idx_session_annotations_run ON session_annotations(run_id)`,
		// Project every source into one monotonic item revision in its
		// owner's transaction.
		`CREATE TRIGGER IF NOT EXISTS revise_observed_inputs AFTER UPDATE OF response ON model_calls
		 WHEN OLD.response IS NULL AND NEW.response IS NOT NULL BEGIN
			UPDATE history_items SET revision=revision+1 WHERE item_id IN
				(SELECT item_id FROM session_inputs WHERE applied_call_id=NEW.id AND run_id=NEW.run_id);
		END`,
		`CREATE TRIGGER IF NOT EXISTS revise_parent_item AFTER INSERT ON runs WHEN NEW.spawned_by_item_id IS NOT NULL BEGIN
			UPDATE history_items SET revision=revision+1 WHERE item_id=NEW.spawned_by_item_id;
		END`,
		`CREATE INDEX IF NOT EXISTS idx_session_annotations_item ON session_annotations(item_id)`,
	}

	return stmts
}

func digestCheck(column string) string {
	return fmt.Sprintf("length(%[1]s) = %[2]d AND %[1]s NOT GLOB '*[^0-9a-f]*'", column, 2*sha256.Size)
}

func installationIDCheck(column string) string {
	zero := uuid.Nil.String()
	glob := strings.ReplaceAll(zero, "0", "[0-9a-f]")
	return fmt.Sprintf("%[1]s GLOB '%[2]s' AND %[1]s <> '%[3]s'", column, glob, zero)
}

func serverNameCheck() string {
	return fmt.Sprintf("length(name) BETWEEN 1 AND %d AND name NOT GLOB '*[^a-z0-9._-]*' AND substr(name, 1, 1) GLOB '[a-z0-9]'", identity.MaximumMCPServerNameCharacters)
}

func mcpOAuthExchangeClaimsSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_oauth_exchange_claims (
			server TEXT PRIMARY KEY NOT NULL REFERENCES mcp_servers(name) ON DELETE CASCADE,
			target_fingerprint TEXT NOT NULL CHECK (%s),
			claim TEXT NOT NULL CHECK (claim <> '')
		)`, digestCheck("target_fingerprint"))
}

func mcpOAuthSessionsSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_oauth_sessions (
			server TEXT PRIMARY KEY NOT NULL REFERENCES mcp_servers(name) ON DELETE CASCADE,
			target_fingerprint TEXT NOT NULL CHECK (%s),
			binding TEXT NOT NULL CHECK (binding <> ''),
			%s
		)`, digestCheck("target_fingerprint"), oauthSession.Definition())
}

func checkpointPluginsSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS executor_checkpoint_plugins (
			run_id TEXT NOT NULL REFERENCES executor_checkpoints(run_id) ON DELETE CASCADE,
			installation_id TEXT NOT NULL CHECK (%s),
			digest TEXT NOT NULL CHECK (%s),
			PRIMARY KEY(run_id, installation_id, digest)
		)`, installationIDCheck("installation_id"), digestCheck("digest"))
}
