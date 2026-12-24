package persistence

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/identity"
	wire "github.com/Tangerg/flame/sdk/go/mcpconnector"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

// Canonical postorder places the owning Run last in every parked or accepted tree.
const pendingRootRunSQL = `json_extract(pending, '$.continuations[#-1].runId')`

func invocationStates(states ...modelref.InvocationState) string {
	values := make([]string, len(states))
	for i, state := range states {
		values[i] = string(state)
	}
	return "state IN ('" + strings.Join(values, "','") + "')"
}

const retireAttemptContent = `UPDATE model_attempts SET endpoint_json=NULL,outcome_evidence=NULL,endpoint_failure='',segment_id=NULL`
const retireSessionAttemptContent = retireAttemptContent + ` WHERE session_id=OLD.id AND run_id IS NULL AND endpoint_json IS NOT NULL;`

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
 retired_outcome TEXT CHECK(retired_outcome != ''),
 retired_ending TEXT,
 retired_effects TEXT,
 retired_finished_at INTEGER,
 UNIQUE (installation_id, contribution, source_name, source_id, source_version)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_background_recent
			ON project_background_runs (project_id, admitted_at DESC, run_id DESC)`,
		`CREATE TABLE IF NOT EXISTS plugin_initialization (id INTEGER PRIMARY KEY CHECK (id = 1))`,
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
		`CREATE TABLE IF NOT EXISTS execution_trees (root_id TEXT PRIMARY KEY, session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE, writer TEXT NOT NULL, sequence INTEGER NOT NULL, commit_id TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS execution_tree_commits (root_id TEXT NOT NULL REFERENCES execution_trees(root_id) ON DELETE CASCADE, sequence INTEGER NOT NULL, commit_id TEXT NOT NULL, batch BLOB NOT NULL, PRIMARY KEY(root_id,sequence), UNIQUE(root_id,commit_id))`,
		`CREATE INDEX IF NOT EXISTS idx_execution_trees_session ON execution_trees(session_id)`,
		`CREATE TABLE IF NOT EXISTS executor_checkpoints (
			root_member_id TEXT    PRIMARY KEY,
			session_id      TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			build_id        TEXT    NOT NULL,
			payload         BLOB    NOT NULL,
			UNIQUE(root_member_id, session_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_executor_checkpoints_session
			ON executor_checkpoints(session_id)`,
		// The partial unique index is the durable one-non-terminal-root-tree-per-Session
		// guarantee. Open interrupts live in the interrupts table because two copies of
		// one park would be two answers. The admission INSERT is the capabilities column's
		// only writer, which keeps it frozen by construction.
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS runs (
			run_id             TEXT    PRIMARY KEY,
			session_id         TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			spawned_by_item_id TEXT    NOT NULL DEFAULT '',
			parent_run_id      TEXT    NOT NULL DEFAULT '',
			root_run_id        TEXT    NOT NULL DEFAULT '',
			state              TEXT    GENERATED ALWAYS AS (
				CASE
					WHEN outcome != '' THEN '%[3]s'
					WHEN active_segment_id != '' THEN '%[1]s'
					ELSE '%[2]s'
				END
			) VIRTUAL,
			active_segment_id  TEXT    NOT NULL DEFAULT '',
			commit_segment_id  TEXT    NOT NULL DEFAULT '',
			commit_id          TEXT    NOT NULL DEFAULT '',
			outcome            TEXT    NOT NULL DEFAULT '',
			provider           TEXT    NOT NULL DEFAULT '',
			model              TEXT    NOT NULL DEFAULT '',
			reasoning_effort   TEXT    NOT NULL DEFAULT '',
			goal_incarnation_id      TEXT    NOT NULL DEFAULT '',
			ending             TEXT    NOT NULL DEFAULT '',
			steps              INTEGER NOT NULL DEFAULT 0,
			active_duration_ns INTEGER NOT NULL DEFAULT 0,
			usage              TEXT    NOT NULL DEFAULT '' CHECK (usage = '' OR (json_valid(usage) AND (json_type(usage,'$.partial') IS NULL OR (json_type(usage,'$.partial') IS 'true' AND steps >= 2)) AND (
				(json_type(usage,'$.total') IS 'object' AND json_remove(usage,'$.total','$.partial') = '{}') OR
				(json_type(usage,'$.byModel') IS 'object' AND json_remove(usage,'$.byModel','$.partial') = '{}') OR
				(json_type(usage,'$.unreportedModels') IS 'array' AND json_remove(usage,'$.unreportedModels') = '{}')
			))),
			context_tokens     INTEGER NOT NULL DEFAULT 0 CHECK (context_tokens >= 0),
			unresolved_effects TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(unresolved_effects) AND json_type(unresolved_effects) = 'array'),
			capabilities       TEXT    NOT NULL DEFAULT '' CHECK (capabilities = '' OR json_valid(capabilities)),
			max_model_calls    INTEGER NOT NULL DEFAULT 0 CHECK (max_model_calls >= 0),
			generation         TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(generation)),
			message_mark       INTEGER CHECK (message_mark IS NULL OR message_mark >= 0),
			created_at         INTEGER NOT NULL,
			finished_at        INTEGER NOT NULL DEFAULT 0,
			updated_at         INTEGER NOT NULL,
			UNIQUE (run_id, session_id),
			CHECK (
				(spawned_by_item_id = '' AND parent_run_id = '' AND root_run_id = '') OR
				(spawned_by_item_id != '' AND parent_run_id != '' AND root_run_id != '' AND
				 parent_run_id != run_id AND root_run_id != run_id)
			),
			CHECK (root_run_id = '' OR goal_incarnation_id = ''),
			CHECK (root_run_id = '' OR message_mark IS NULL),
			CHECK (root_run_id = '' OR max_model_calls = 0),
			CHECK (outcome = '' OR active_segment_id = ''),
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
		// Admission outlives session history. Freeze settlement only when the live owner is removed.
		`CREATE TRIGGER IF NOT EXISTS retain_background_settlement BEFORE DELETE ON runs
 BEGIN
 UPDATE project_background_runs SET retired_outcome=OLD.outcome,retired_ending=OLD.ending,
 retired_effects=OLD.unresolved_effects,retired_finished_at=OLD.finished_at WHERE run_id=OLD.run_id AND retired_finished_at IS NULL;
 END`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_runs_session_active
			ON runs(session_id) WHERE ` + activeRootRunPredicate,
		`CREATE INDEX IF NOT EXISTS idx_runs_session_non_terminal
			ON runs(session_id, state) WHERE ` + nonTerminalRunPredicate,
		`CREATE INDEX IF NOT EXISTS idx_runs_catalog
			ON runs(` + runCatalogOrder + `)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_session
			ON runs(session_id, ` + runCatalogOrder + `)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_session_activity
			ON runs(session_id, updated_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_session_recent_root
			ON runs(session_id, ` + runCatalogOrder + `) WHERE ` + rootRunPredicate,
		`CREATE INDEX IF NOT EXISTS idx_runs_root
			ON runs(root_run_id) WHERE root_run_id != ''`,
		`CREATE INDEX IF NOT EXISTS idx_runs_parent
			ON runs(parent_run_id, spawned_by_item_id) WHERE parent_run_id != ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_runs_commit
			ON runs(commit_id) WHERE commit_id != ''`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS model_invocations (
			logical_request TEXT NOT NULL CHECK (json_valid(logical_request)),
			logical_purpose TEXT NOT NULL CHECK (logical_purpose IN ('%[1]s','%[2]s')),
			call_id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			run_id TEXT NOT NULL,
			segment_id TEXT NOT NULL,
			state TEXT NOT NULL CHECK (%[3]s),
			started_at INTEGER NOT NULL,
			finished_at INTEGER,
			first_output_latency_millis INTEGER CHECK (first_output_latency_millis IS NULL OR (%[4]s AND first_output_latency_millis >= 0)),
			outcome_evidence TEXT CHECK (outcome_evidence IS NULL OR (%[4]s AND json_valid(outcome_evidence) AND json_type(outcome_evidence) = 'object')),
			FOREIGN KEY (run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE,
			CHECK ((state='%[5]s') = (finished_at IS NULL) AND (finished_at IS NULL OR finished_at >= started_at))
		)`, run.ModelConversation, run.ModelIndependent, invocationStates(modelref.InvocationState("").Values()...),
			invocationStates(modelref.InvocationCompleted, modelref.InvocationFailed), modelref.InvocationStarted),
		`CREATE INDEX IF NOT EXISTS idx_model_invocations_trajectory ON model_invocations(run_id, started_at DESC, call_id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_model_invocations_session ON model_invocations(session_id, started_at, call_id)`,
		`CREATE INDEX IF NOT EXISTS idx_model_invocations_open ON model_invocations(state) WHERE finished_at IS NULL`,
		// A physical attempt owns its original accounting dimensions. Only the
		// request and response belong to the removable history.
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS model_attempts (
			call_id TEXT PRIMARY KEY,
			caller_id TEXT NOT NULL UNIQUE,
			open_digest TEXT,
			origin TEXT NOT NULL,
			provider TEXT NOT NULL,
			model TEXT NOT NULL,
			session_id TEXT,
			run_id TEXT,
			segment_id TEXT,
			endpoint_project_id TEXT,
			state TEXT NOT NULL CHECK (%[1]s),
			started_at INTEGER NOT NULL,
			finished_at INTEGER,
			tokens TEXT CHECK (tokens IS NULL OR (json_valid(tokens) AND json_type(tokens)='object')),
			endpoint_cost_nano_usd INTEGER CHECK (endpoint_cost_nano_usd IS NULL OR (endpoint_cost_nano_usd >= 0 AND tokens IS NOT NULL)),
			endpoint_json TEXT CHECK (endpoint_json IS NULL OR (json_valid(endpoint_json) AND json_extract(endpoint_json,'$.kind') IN ('%[2]s','%[3]s'))),
			outcome_evidence TEXT CHECK (outcome_evidence IS NULL OR (%[4]s AND json_valid(outcome_evidence) AND json_type(outcome_evidence) = 'object')),
			endpoint_failure TEXT NOT NULL DEFAULT '',
			CHECK (run_id IS NULL OR session_id IS NOT NULL),
			CHECK ((open_digest IS NULL) = (finished_at IS NOT NULL)),
			CHECK (endpoint_json IS NOT NULL OR (outcome_evidence IS NULL AND endpoint_failure='')),
			CHECK ((state='%[5]s') = (finished_at IS NULL) AND (finished_at IS NULL OR finished_at >= started_at))
		)`, invocationStates(modelref.InvocationState("").Values()...), modelref.EndpointChat, modelref.EndpointEmbedding,
			invocationStates(modelref.InvocationCompleted, modelref.InvocationFailed), modelref.InvocationStarted),
		`CREATE INDEX IF NOT EXISTS idx_attempts_run ON model_attempts(run_id) WHERE endpoint_json IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_attempts_session ON model_attempts(session_id,started_at,call_id)`,
		`CREATE INDEX IF NOT EXISTS idx_attempts_time ON model_attempts(started_at,call_id)`,
		`CREATE VIEW IF NOT EXISTS visible_model_attempts AS SELECT * FROM model_attempts WHERE endpoint_json IS NOT NULL`,
		`CREATE TRIGGER IF NOT EXISTS retire_run_attempts BEFORE DELETE ON runs BEGIN ` +
			retireAttemptContent + ` WHERE run_id=OLD.run_id AND endpoint_json IS NOT NULL; END`,
		`CREATE TRIGGER IF NOT EXISTS retire_session_attempts BEFORE DELETE ON sessions BEGIN ` +
			retireSessionAttemptContent + ` END`,
		`CREATE TRIGGER IF NOT EXISTS replace_session_attempts AFTER UPDATE OF history_id ON sessions
			WHEN OLD.history_id <> NEW.history_id BEGIN ` + retireSessionAttemptContent + ` END`,
		`CREATE TABLE IF NOT EXISTS installed_tool_callers (call_id TEXT PRIMARY KEY, caller_json TEXT NOT NULL CHECK(json_valid(caller_json)))`,
		`CREATE TRIGGER IF NOT EXISTS immutable_installed_tool_caller BEFORE UPDATE ON installed_tool_callers BEGIN SELECT RAISE(ABORT,'installed Tool caller is immutable'); END`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS tool_invocations (
			call_id     TEXT    NOT NULL,
			item_id     TEXT    NOT NULL,
			session_id  TEXT    NOT NULL,
			run_id      TEXT    NOT NULL,
			segment_id  TEXT    NOT NULL,
			state       TEXT    NOT NULL,
			started_at  INTEGER NOT NULL,
			finished_at INTEGER,
			result_digest TEXT,
			model_result TEXT,
			source_message_seq INTEGER REFERENCES messages(seq) ON DELETE SET NULL,
			FOREIGN KEY (run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE,
			CHECK (state IN ('%[1]s', '%[2]s', '%[3]s')),
			CHECK (
				(state = '%[2]s' AND result_digest IS NOT NULL AND result_digest != '' AND
				 model_result IS NOT NULL AND json_valid(model_result) AND json_type(model_result) = 'object') OR
				(state != '%[2]s' AND result_digest IS NULL AND model_result IS NULL AND source_message_seq IS NULL)
			),
			CHECK (
				(state = '%[1]s' AND finished_at IS NULL) OR
				(state != '%[1]s' AND finished_at IS NOT NULL AND finished_at >= started_at)
			),
			PRIMARY KEY (call_id, segment_id),
			UNIQUE (item_id, segment_id)
		)`,
			string(runs.ToolInvocationStarted),
			string(runs.ToolInvocationCompleted),
			string(runs.ToolInvocationIncomplete),
		),
		`CREATE INDEX IF NOT EXISTS idx_tool_invocations_session
			ON tool_invocations(session_id, started_at, call_id, segment_id)`,
		`CREATE INDEX IF NOT EXISTS idx_tool_invocations_run
			ON tool_invocations(run_id, segment_id)`,
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_tool_invocations_open
			ON tool_invocations(state) WHERE state = '%s'`, string(runs.ToolInvocationStarted)),
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_tool_invocations_result
			ON tool_invocations(call_id) WHERE result_digest IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_tool_invocations_message
			ON tool_invocations(source_message_seq) WHERE source_message_seq IS NOT NULL`,
		`CREATE TRIGGER IF NOT EXISTS require_settled_model_invocations
			BEFORE UPDATE OF outcome ON runs
			WHEN OLD.outcome = '' AND NEW.outcome != ''
			 AND (EXISTS (SELECT 1 FROM model_invocations WHERE run_id = NEW.run_id AND finished_at IS NULL)
              OR EXISTS (SELECT 1 FROM model_attempts WHERE run_id=NEW.run_id AND finished_at IS NULL))
			BEGIN
				SELECT RAISE(ABORT, 'model invocations must settle before run terminalization');
			END`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS child_run_start_reservations (
			member_id  TEXT PRIMARY KEY,
			run_id     TEXT NOT NULL UNIQUE,
			session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			payload    BLOB NOT NULL,
			created_at INTEGER NOT NULL,
			state      TEXT NOT NULL DEFAULT '%[1]s'
			           CHECK (state IN ('%[1]s', '%[2]s', '%[3]s'))
		)`,
			reservedState,
			runs.ChildRunStarted.String(),
			runs.ChildRunStartAborted.String(),
		),
		`CREATE INDEX IF NOT EXISTS idx_child_run_start_reservations_session
			ON child_run_start_reservations(session_id)`,
		`CREATE TABLE IF NOT EXISTS interrupts (
			version TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
			pending      TEXT NOT NULL,
			root_run_id  TEXT GENERATED ALWAYS AS (` + pendingRootRunSQL + `) STORED NOT NULL UNIQUE REFERENCES runs(run_id) ON DELETE CASCADE,
			root_member_id TEXT GENERATED ALWAYS AS (json_extract(pending, '$.continuations[#-1].memberId')) STORED NOT NULL UNIQUE,
			created_at TEXT GENERATED ALWAYS AS (rtrim(json_extract(pending, '$.createdAt'), 'Z')) STORED NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_interrupts_order ON interrupts(created_at, root_run_id)`,
		`CREATE TABLE IF NOT EXISTS request_previews (
            id TEXT PRIMARY KEY,
            root_run_id TEXT NOT NULL REFERENCES interrupts(root_run_id) ON DELETE CASCADE,
            item_id TEXT NOT NULL REFERENCES history_items(item_id) ON DELETE CASCADE,
            expires_at INTEGER NOT NULL,
            proposal TEXT NOT NULL
        )`,
		`CREATE INDEX IF NOT EXISTS idx_request_previews_expiry ON request_previews(expires_at)`,
		`CREATE TABLE IF NOT EXISTS accepted_continuations (
			pending     TEXT NOT NULL,
			root_run_id TEXT GENERATED ALWAYS AS (` + pendingRootRunSQL + `) STORED NOT NULL UNIQUE,
			session_id  TEXT NOT NULL,
			segments    TEXT NOT NULL,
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
			cwd            TEXT    NOT NULL,
			to_run_id      TEXT    NOT NULL,
			restore_history INTEGER NOT NULL CHECK (restore_history IN (0,1)),
			receipt_key    TEXT    NOT NULL UNIQUE REFERENCES idempotency_records(key) ON DELETE RESTRICT,
			FOREIGN KEY (to_run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE RESTRICT
		)`,
		`CREATE TABLE IF NOT EXISTS pending_skill_move (
			id                INTEGER PRIMARY KEY CHECK (id = 1),
			name              TEXT NOT NULL,
			destination       TEXT NOT NULL,
			directory_id      TEXT NOT NULL CHECK (length(directory_id) > 0),
			document_revision TEXT NOT NULL CHECK (length(document_revision) > 0),
 prepared_result BLOB NOT NULL CHECK (length(prepared_result)>0),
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
            command_key TEXT,
            archived_body BLOB,
            archived_observation TEXT CHECK (archived_observation IN ('sent','included')),
            applied_call_id TEXT REFERENCES model_invocations(call_id) ON DELETE SET NULL,
            CHECK (archived_body IS NULL OR command_key IS NULL),
            CHECK (archived_observation IS NULL OR applied_call_id IS NULL),
            FOREIGN KEY (run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE
        )`,
		`CREATE INDEX IF NOT EXISTS idx_session_inputs ON session_inputs(session_id, seq)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_run_opening ON session_inputs(run_id) WHERE origin='` + string(transcript.UserInputOpening) + `'`,
		`CREATE INDEX IF NOT EXISTS idx_input_call ON session_inputs(applied_call_id) WHERE applied_call_id IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS history_items (
            revision INTEGER NOT NULL DEFAULT 1,
			seq         INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id  TEXT    NOT NULL,
			run_id      TEXT    NOT NULL,
			item_id     TEXT    NOT NULL UNIQUE,
			occurred_at INTEGER NOT NULL,
			payload     TEXT    NOT NULL,
			UNIQUE (item_id, session_id),
			FOREIGN KEY (run_id, session_id) REFERENCES runs(run_id, session_id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_history_items_session
			ON history_items(session_id, seq)`,
		`CREATE INDEX IF NOT EXISTS idx_history_items_run
			ON history_items(run_id, seq)`,
		`CREATE INDEX IF NOT EXISTS idx_history_items_trajectory
			ON history_items(session_id, occurred_at, item_id)`,
		`CREATE INDEX IF NOT EXISTS idx_history_items_tool_results
			ON history_items(` + recordedToolSource + `, seq) WHERE ` + completedToolResult,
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
		pluginReleaseServersSchema(),
		`CREATE TRIGGER IF NOT EXISTS immutable_plugin_release_server BEFORE UPDATE ON plugin_release_servers
            BEGIN SELECT RAISE(ABORT,'admitted release is immutable'); END`,
		`CREATE TABLE IF NOT EXISTS plugin_installations (
            id TEXT PRIMARY KEY,
            version TEXT NOT NULL CHECK (version <> ''),
            source BLOB NOT NULL CHECK (json_valid(CAST(source AS TEXT))),
            selected_digest TEXT NOT NULL REFERENCES plugin_releases(digest),
            staged_digest TEXT REFERENCES plugin_releases(digest) CHECK (staged_digest IS NOT selected_digest),
            staged_source BLOB CHECK (staged_source IS NULL OR json_valid(CAST(staged_source AS TEXT))),
            management TEXT NOT NULL CHECK (management IN ('manual','distribution')),
            follow_catalog TEXT NOT NULL DEFAULT '' CHECK (follow_catalog = '' OR management = 'manual'),
            enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
            CHECK ((staged_source IS NULL) = (staged_digest IS NULL))
        )`,
		`CREATE TABLE IF NOT EXISTS plugin_compositions (
            reference TEXT PRIMARY KEY,
            revision TEXT NOT NULL CHECK(revision <> ''),
            members TEXT NOT NULL CHECK(json_type(members)='array')
        )`,
		`CREATE TABLE IF NOT EXISTS plugin_provider_selections (
            role TEXT PRIMARY KEY CHECK(length(role) BETWEEN 1 AND 256),
            revision TEXT NOT NULL CHECK(revision <> ''),
            choice TEXT CHECK(choice IS NULL OR json_type(choice)='object')
        )`,
		pluginBindingRecordsSchema(),
		pluginBindingUnitsSchema(),
		`CREATE TABLE IF NOT EXISTS run_maintenance (
			run_id TEXT PRIMARY KEY REFERENCES runs(run_id) ON DELETE CASCADE,
			workspace TEXT NOT NULL CHECK (workspace <> ''),
			project_id TEXT NOT NULL,
			message_count INTEGER NOT NULL CHECK (message_count >= 0),
			transcript TEXT NOT NULL,
			maintainers TEXT NOT NULL CHECK (json_type(maintainers) IS 'array' AND json_array_length(maintainers) > 0)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_plugin_binding_units_source
			ON plugin_binding_units(installation_id,release_digest,unit_id)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plugin_commands (
			retired_at INTEGER,
			id TEXT NOT NULL PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 256),
			binding_json TEXT CHECK (json_valid(binding_json) AND json_type(binding_json)='object'),
			binding_digest TEXT REFERENCES plugin_binding_records(digest),
			phase TEXT NOT NULL CHECK (phase IN ('%[1]s','%[2]s','%[3]s','%[4]s','%[5]s')),
			CHECK ((binding_json IS NULL) = (binding_digest IS NULL)),
			CHECK (binding_json IS NOT NULL OR phase='%[5]s'),
			CHECK ((retired_at IS NOT NULL) = (phase='%[5]s'))
		)`, plugin.CommandPrepared, plugin.CommandDispatched, plugin.CommandSucceeded, plugin.CommandRefused, plugin.CommandRetired),
		`CREATE INDEX IF NOT EXISTS idx_plugin_command_binding ON plugin_commands(binding_digest)`,
		`CREATE TRIGGER IF NOT EXISTS immutable_plugin_command BEFORE UPDATE OF id,binding_json,binding_digest ON plugin_commands
            BEGIN SELECT RAISE(ABORT,'command binding is immutable'); END`,
		fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS plugin_command_phase BEFORE UPDATE OF phase ON plugin_commands
			WHEN NOT (NEW.phase=OLD.phase OR (OLD.phase='%[1]s' AND NEW.phase IN ('%[2]s','%[5]s'))
				OR (OLD.phase='%[2]s' AND NEW.phase IN ('%[3]s','%[4]s')))
			BEGIN SELECT RAISE(ABORT,'command phase cannot regress'); END`,
			plugin.CommandPrepared, plugin.CommandDispatched, plugin.CommandSucceeded, plugin.CommandRefused, plugin.CommandRetired),
		`CREATE TABLE IF NOT EXISTS plugin_installation_values (
            installation_id TEXT NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
            input_id TEXT NOT NULL CHECK (length(input_id) > 0),
            value TEXT NOT NULL,
            PRIMARY KEY (installation_id, input_id)
        )`,
		`CREATE TABLE IF NOT EXISTS plugin_installation_disabled (
            installation_id TEXT NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
            kind TEXT NOT NULL CHECK (kind IN ('server', 'skill')),
            name TEXT NOT NULL CHECK (length(name) > 0),
            PRIMARY KEY (installation_id, kind, name)
        )`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_sources (
            id              INTEGER PRIMARY KEY,
            origin          TEXT NOT NULL CHECK (origin IN ('%[2]s', '%[3]s')),
            installation_id TEXT REFERENCES plugin_installations(id) ON DELETE CASCADE,
            name            TEXT NOT NULL CHECK (%[1]s),
            CHECK ((origin = '%[2]s') = (installation_id IS NULL)),
            UNIQUE (id, origin)
        )`, serverNameCheck(), mcpserver.OriginUser, mcpserver.OriginInstallation),
		fmt.Sprintf(`CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_sources_user
            ON mcp_sources(name) WHERE origin = '%s'`, mcpserver.OriginUser),
		fmt.Sprintf(`CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_sources_installation
            ON mcp_sources(installation_id, name) WHERE origin = '%s'`, mcpserver.OriginInstallation),
		`CREATE TABLE IF NOT EXISTS pending_mcp_directory_changes (
			intent TEXT NOT NULL CHECK (json_valid(intent)),
			invocation TEXT GENERATED ALWAYS AS (json_extract(intent, '$.invocation.id')) STORED NOT NULL UNIQUE,
			connector TEXT GENERATED ALWAYS AS (json_extract(intent, '$.connector.installation')) STORED NOT NULL,
			name TEXT GENERATED ALWAYS AS (json_extract(intent, '$.change.name')) STORED NOT NULL,
			receipt_key TEXT NOT NULL UNIQUE REFERENCES idempotency_records(key) ON DELETE RESTRICT,
			UNIQUE(connector,name)
		)`,
		`CREATE TABLE IF NOT EXISTS pending_mcp_authorization_starts (
			intent TEXT NOT NULL CHECK (json_valid(intent)),
			invocation TEXT GENERATED ALWAYS AS (json_extract(intent, '$.invocation.id')) STORED NOT NULL UNIQUE,
			connector TEXT GENERATED ALWAYS AS (json_extract(intent, '$.connector.installation')) STORED NOT NULL,
			epoch TEXT GENERATED ALWAYS AS (json_extract(intent, '$.start.epoch')) STORED NOT NULL,
			name TEXT GENERATED ALWAYS AS (json_extract(intent, '$.start.name')) STORED NOT NULL,
			receipt_key TEXT NOT NULL UNIQUE REFERENCES idempotency_records(key) ON DELETE RESTRICT,
			UNIQUE(connector,epoch,name)
		)`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_authorization_routes (
			attempt TEXT PRIMARY KEY,
			connector TEXT NOT NULL CHECK (json_valid(connector)),
			name TEXT NOT NULL CHECK (%s),
			epoch TEXT NOT NULL CHECK (length(epoch) > 0)
		)`, serverNameCheck()),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS pending_mcp_authorization_finishes (
			attempt TEXT PRIMARY KEY REFERENCES mcp_authorization_routes(attempt) ON DELETE RESTRICT,
			outcome TEXT NOT NULL CHECK (outcome IN ('%s', '%s', '%s','%s','%s')),
			invocation TEXT NOT NULL CHECK (json_valid(invocation))
		)`, wire.Succeeded, wire.Failed, wire.Canceled, wire.Denied, wire.Expired),
		`CREATE TABLE IF NOT EXISTS mcp_launch_grants (
			grant_id TEXT NOT NULL PRIMARY KEY,
			connector TEXT NOT NULL,
			source_id INTEGER NOT NULL REFERENCES mcp_sources(id) ON DELETE CASCADE,
			material BLOB NOT NULL,
			proposal TEXT UNIQUE REFERENCES pending_mcp_directory_changes(invocation) ON DELETE RESTRICT
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_active_launch_grant
			ON mcp_launch_grants(connector,source_id) WHERE proposal IS NULL`,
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
		fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS retire_ungranted_mcp_source
			AFTER DELETE ON mcp_launch_grants
			WHEN NOT EXISTS (SELECT 1 FROM mcp_launch_grants WHERE source_id=OLD.source_id)
			BEGIN DELETE FROM mcp_sources WHERE id=OLD.source_id AND origin='%s'; END`, mcpserver.OriginUser),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_tool_exposure (
            source_id INTEGER NOT NULL REFERENCES mcp_sources(id) ON DELETE CASCADE,
            revision TEXT NOT NULL CHECK(length(revision)>0),
            enabled INTEGER NOT NULL CHECK(enabled IN(0,1)),
            tool_name TEXT NOT NULL CHECK (
                length(tool_name) BETWEEN 1 AND %d AND
                tool_name NOT GLOB '*[^A-Za-z0-9_.-]*'
            ),
            PRIMARY KEY (source_id, tool_name)
        )`, mcpserver.MaximumRemoteToolNameCharacters),
		fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS limit_mcp_tool_exposure_insert
            BEFORE INSERT ON mcp_tool_exposure
            WHEN NOT EXISTS (
                SELECT 1 FROM mcp_tool_exposure WHERE source_id = NEW.source_id AND tool_name = NEW.tool_name
            ) AND (SELECT count(*) FROM mcp_tool_exposure WHERE source_id = NEW.source_id) >= %d
            BEGIN
                SELECT RAISE(ABORT, 'MCP tool exposure limit exceeded');
            END`, mcpserver.MaxRemoteToolsPerServer),
		mcpOAuthExchangeClaimsSchema(),
		mcpOAuthSessionsSchema(),
		`CREATE TABLE IF NOT EXISTS messages (
			seq        INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			message    TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_session
			ON messages(session_id, seq)`,
		`CREATE TABLE IF NOT EXISTS plan_documents (
			digest TEXT PRIMARY KEY NOT NULL,
			content TEXT NOT NULL CHECK(json_valid(content))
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
 author TEXT NOT NULL CHECK(json_valid(author)),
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
			capabilities TEXT  NOT NULL DEFAULT '' CHECK (capabilities = '' OR json_valid(capabilities)),
			author TEXT NOT NULL CHECK(json_valid(author)),
 max_model_calls INTEGER NOT NULL DEFAULT 0 CHECK(max_model_calls>=0),
 incarnation_id   TEXT    NOT NULL CHECK (incarnation_id <> ''),
			revision   INTEGER NOT NULL CHECK (revision > 0),
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		approvalRulesSchema(),
		// Session and connector cascades also change the rules a caller reviewed.
		approvalRulesChanged("INSERT"),
		approvalRulesChanged("UPDATE"),
		approvalRulesChanged("DELETE"),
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
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS idempotency_records (
			key          TEXT PRIMARY KEY,
			kind         TEXT NOT NULL CHECK (kind IN ('%[1]s','%[2]s','%[3]s','%[8]s','%[12]s','%[13]s')),
			fingerprint  TEXT NOT NULL,
			method       TEXT NOT NULL,
			request_id   TEXT NOT NULL,
			decided_at   INTEGER NOT NULL,
			settlement_owner TEXT NOT NULL DEFAULT 'local' CHECK(settlement_owner IN ('local','plan','workflow')),
			plugin_id    TEXT UNIQUE REFERENCES plugin_commands(id),
			payload      BLOB,
			expires_at   INTEGER,
			operation    TEXT,
			session_id   TEXT,
			run_id       TEXT,
			segment_id   TEXT,
			user_item_id TEXT,
			admitted_history_id TEXT,
			steer_input BLOB,
			material_run_id TEXT REFERENCES runs(run_id) ON DELETE SET NULL,
			CHECK ((kind = '%[12]s') = (plugin_id IS NOT NULL)),
			CHECK ((kind = '%[3]s') = (admitted_history_id IS NOT NULL)),
			CHECK (kind <> '%[3]s' OR material_run_id IS NULL OR material_run_id = run_id),
			CHECK (
				(kind IN ('%[1]s','%[2]s','%[8]s')
					AND payload IS NOT NULL AND expires_at IS NOT NULL
					AND operation IS NULL AND session_id IS NULL AND run_id IS NULL
					AND segment_id IS NULL AND user_item_id IS NULL AND steer_input IS NULL
					AND (kind = '%[1]s' OR material_run_id IS NULL)
					AND (kind <> '%[8]s' OR CAST(payload AS TEXT) IN ('%[9]s','%[10]s','%[11]s')))
				OR (kind = '%[12]s' AND payload IS NULL AND expires_at IS NULL AND operation IS NULL AND run_id IS NULL AND material_run_id IS NULL)
				OR (kind = '%[13]s' AND payload IS NULL AND expires_at IS NULL AND material_run_id IS NULL
					AND operation IS NULL AND run_id IS NULL AND session_id IS NULL AND steer_input IS NULL)
				OR (kind = '%[3]s'
					AND payload IS NULL AND expires_at IS NULL
					AND operation IS NOT NULL AND session_id IS NOT NULL AND run_id IS NOT NULL
					AND segment_id IS NOT NULL AND user_item_id IS NOT NULL
					AND ((operation IN ('%[4]s','%[5]s','%[7]s') AND steer_input IS NULL)
						OR (operation = '%[6]s' AND steer_input IS NOT NULL)))
			)
		)`, idempotencyPendingResponse, idempotencyResponse, idempotencyRunAcceptance,
			runs.CommandStartOpening, runs.CommandResumeOpening, runs.CommandSteerInput, runs.CommandGoalRoundOpening,
			idempotencyCancellationRefusal, cancellationTargetFinished, cancellationTargetMissing, cancellationUnconfirmed, idempotencyPlugin, idempotencyExpired),
		`CREATE INDEX IF NOT EXISTS idx_idempotency_records_expires_at
			ON idempotency_records(expires_at) WHERE expires_at IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_idempotency_records_material_run
			ON idempotency_records(material_run_id) WHERE material_run_id IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS pending_worktree_forks (
			checkout_id   TEXT PRIMARY KEY,
			checkout_path TEXT NOT NULL,
            source_id TEXT NOT NULL,
			source_path   TEXT NOT NULL,
			repository    TEXT NOT NULL,
			base          TEXT NOT NULL,
			patch         TEXT NOT NULL,
			backend       TEXT NOT NULL,
			writer_id     TEXT NOT NULL UNIQUE,
			receipt_key   TEXT NOT NULL UNIQUE REFERENCES idempotency_records(key),
			history       BLOB NOT NULL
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
		`CREATE TABLE IF NOT EXISTS executor_checkpoint_bindings (
			root_member_id TEXT NOT NULL REFERENCES executor_checkpoints(root_member_id) ON DELETE CASCADE,
			binding_digest TEXT NOT NULL REFERENCES plugin_binding_records(digest),
			PRIMARY KEY(root_member_id, binding_digest)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_executor_checkpoint_binding ON executor_checkpoint_bindings(binding_digest)`,
		`CREATE TRIGGER IF NOT EXISTS discard_unreferenced_checkpoint_binding
			AFTER DELETE ON executor_checkpoint_bindings
			BEGIN
				DELETE FROM plugin_binding_records WHERE digest=OLD.binding_digest
					AND NOT EXISTS(SELECT 1 FROM executor_checkpoint_bindings WHERE binding_digest=OLD.binding_digest)
					AND NOT EXISTS(SELECT 1 FROM plugin_commands WHERE binding_digest=OLD.binding_digest);
			END`,
		checkpointResourceReferencesSchema(),
		`CREATE INDEX IF NOT EXISTS idx_executor_checkpoint_resource_installation
			ON executor_checkpoint_resource_references(installation_id)`,
		pendingBindingDigestsSchema(),
		pendingReleaseReferencesSchema(),
		// A retained item keeps its annotations across rollbacks. Reusing an
		// archived ID must never resurrect a deleted item's observations.
		`CREATE TABLE IF NOT EXISTS session_annotations (
			command_id TEXT PRIMARY KEY NOT NULL,
			installation TEXT NOT NULL, release TEXT NOT NULL, contribution TEXT NOT NULL, contract TEXT NOT NULL,
			session_id TEXT NOT NULL, run_id TEXT NOT NULL, item_id TEXT NOT NULL,
            history_id TEXT NOT NULL, digest TEXT NOT NULL, contract_digest TEXT NOT NULL,
            component TEXT NOT NULL CHECK(json_valid(component)), supersedes_id TEXT UNIQUE REFERENCES session_annotations(command_id),
            position TEXT NOT NULL CHECK(json_valid(position)),
            content TEXT NOT NULL CHECK(json_valid(content)),
			created_at_ns INTEGER NOT NULL,
			FOREIGN KEY (item_id,session_id) REFERENCES history_items(item_id,session_id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_session_annotations_session ON session_annotations(session_id)`,
		`CREATE INDEX IF NOT EXISTS idx_session_annotations_run ON session_annotations(run_id)`,
		// Project every source into one monotonic item revision in its
		// owner's transaction. Counting unresolved effects could go backwards.
		`CREATE TRIGGER IF NOT EXISTS revise_observed_inputs AFTER UPDATE OF outcome_evidence ON model_attempts
		 WHEN OLD.outcome_evidence IS NULL AND NEW.outcome_evidence IS NOT NULL BEGIN
			UPDATE history_items SET revision=revision+1 WHERE item_id IN
				(SELECT item_id FROM session_inputs WHERE applied_call_id=NEW.caller_id AND run_id=NEW.run_id);
		END`,
		`CREATE TRIGGER IF NOT EXISTS revise_settled_inputs AFTER UPDATE OF finished_at ON runs
		 WHEN OLD.finished_at=0 AND NEW.finished_at!=0 BEGIN
			UPDATE history_items SET revision=revision+1 WHERE item_id IN
				(SELECT i.item_id FROM session_inputs i WHERE i.run_id=NEW.run_id AND NOT EXISTS
				 (SELECT 1 FROM visible_model_attempts m WHERE m.caller_id=i.applied_call_id AND m.run_id=i.run_id AND m.outcome_evidence IS NOT NULL));
		END`,
		`CREATE TRIGGER IF NOT EXISTS revise_parent_item AFTER INSERT ON runs WHEN NEW.spawned_by_item_id!='' BEGIN
			UPDATE history_items SET revision=revision+1 WHERE item_id=NEW.spawned_by_item_id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS revise_effect_items AFTER UPDATE OF unresolved_effects ON runs
		 WHEN OLD.unresolved_effects!=NEW.unresolved_effects BEGIN
			UPDATE history_items SET revision=revision+1 WHERE item_id IN (
				SELECT item_id FROM tool_invocations WHERE run_id=NEW.run_id AND call_id IN (
					SELECT value ->> '$.effectId' FROM json_each(OLD.unresolved_effects)
					UNION SELECT value ->> '$.effectId' FROM json_each(NEW.unresolved_effects)
				));
		END`,
		`CREATE INDEX IF NOT EXISTS idx_session_annotations_item ON session_annotations(item_id)`,
	}

	return stmts
}

func digestCheck(column string) string {
	return fmt.Sprintf("length(%[1]s) = %[2]d AND %[1]s NOT GLOB '*[^0-9a-f]*'", column, 2*sha256.Size)
}

func installationIDCheck(column string) string {
	var glob strings.Builder
	for index, size := range []int{8, 4, 4, 4, 12} {
		if index > 0 {
			glob.WriteByte('-')
		}
		glob.WriteString(strings.Repeat("[0-9a-f]", size))
	}
	return fmt.Sprintf("%[1]s GLOB '%[2]s' AND %[1]s <> '00000000-0000-0000-0000-000000000000'", column, glob.String())
}

func serverNameCheck() string {
	return fmt.Sprintf("length(name) BETWEEN 1 AND %d AND name NOT GLOB '*[^a-z0-9._-]*' AND substr(name, 1, 1) GLOB '[a-z0-9]'", identity.MaximumMCPServerNameCharacters)
}

func pluginReleasesSchema() string {
	// Restored declarations bypass package parsing. Bind the stored projection
	// to the same admission contract before Frame opens an existing store.
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plugin_releases (
            digest TEXT PRIMARY KEY CHECK (%s),
            declaration TEXT NOT NULL CHECK(json_valid(declaration) AND json_extract(declaration,'$.protocol') IS '%s')
        )`, digestCheck("digest"), plugincontract.Protocol)
}

func pluginReleaseServersSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plugin_release_servers (
            digest TEXT NOT NULL REFERENCES plugin_releases(digest) ON DELETE CASCADE,
            name TEXT NOT NULL CHECK (%s),
            PRIMARY KEY (digest, name)
        )`, serverNameCheck())
}

func mcpOAuthExchangeClaimsSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_oauth_exchange_claims (
			source_id INTEGER PRIMARY KEY REFERENCES mcp_sources(id) ON DELETE CASCADE,
			target_fingerprint TEXT NOT NULL CHECK (%s),
			claim TEXT NOT NULL CHECK (claim <> '')
		)`, digestCheck("target_fingerprint"))
}

func mcpOAuthSessionsSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mcp_oauth_sessions (
			source_id   INTEGER PRIMARY KEY REFERENCES mcp_sources(id) ON DELETE CASCADE,
			target_fingerprint TEXT NOT NULL CHECK (%s),
			binding TEXT NOT NULL CHECK (binding <> ''),
			payload     BLOB NOT NULL CHECK (length(payload) > 0)
		)`, digestCheck("target_fingerprint"))
}

func checkpointResourceReferencesSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS executor_checkpoint_resource_references (
			root_member_id TEXT NOT NULL REFERENCES executor_checkpoints(root_member_id) ON DELETE CASCADE,
			installation_id TEXT NOT NULL CHECK (%s),
			digest TEXT NOT NULL CHECK (%s),
			PRIMARY KEY(root_member_id, installation_id, digest)
		)`, installationIDCheck("installation_id"), digestCheck("digest"))
}

func pluginBindingRecordsSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plugin_binding_records (
			digest TEXT PRIMARY KEY NOT NULL CHECK (%s),
			canonical TEXT NOT NULL CHECK (json_valid(canonical))
		)`, digestCheck("digest"))
}

func pluginBindingUnitsSchema() string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS plugin_binding_units (
			binding_digest TEXT NOT NULL REFERENCES plugin_binding_records(digest) ON DELETE CASCADE,
			installation_id TEXT NOT NULL CHECK (%s),
			release_digest TEXT NOT NULL CHECK (%s),
			unit_id TEXT NOT NULL,
			PRIMARY KEY(binding_digest, installation_id, release_digest, unit_id)
		)`, installationIDCheck("installation_id"), digestCheck("release_digest"))
}

func pendingBindingDigestsSchema() string {
	return `CREATE VIEW IF NOT EXISTS pending_plugin_binding_digests AS
		SELECT binding.binding_digest
		  FROM executor_checkpoint_bindings binding
		  JOIN executor_checkpoints checkpoint USING (root_member_id)
		 WHERE ` + pendingCheckpointCondition + `
		UNION
		SELECT command.binding_digest FROM plugin_commands command
		 WHERE ` + pendingCommandCondition()
}

func pendingReleaseReferencesSchema() string {
	return `CREATE VIEW IF NOT EXISTS pending_plugin_release_references AS
		SELECT reference.installation_id, reference.digest
		  FROM executor_checkpoint_resource_references reference
		  JOIN executor_checkpoints checkpoint USING (root_member_id)
		 WHERE ` + pendingCheckpointCondition + `
		UNION
		SELECT units.installation_id, units.release_digest
		  FROM plugin_binding_units units
		  JOIN pending_plugin_binding_digests pending USING (binding_digest)
        UNION
        SELECT json_extract(maintainer.value, '$.installationId'), json_extract(maintainer.value, '$.digest')
          FROM run_maintenance, json_each(run_maintenance.maintainers) AS maintainer`
}
