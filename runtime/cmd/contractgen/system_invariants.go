package main

const (
	boundaryGoalsLifecycle                 = "goals.lifecycle"
	boundaryRunsAdmission                  = "runs.admission"
	boundaryRunsRecovery                   = "runs.recovery"
	boundaryRunsegmentEvent                = "runsegment.event"
	boundaryRunsegmentOpening              = "runsegment.opening"
	boundaryRunsegmentWaitingSubtreeCancel = "runsegment.waiting_subtree_cancel"
	boundarySessionsDelete                 = "sessions.delete"
	boundarySessionsImport                 = "history.restore"
	boundarySessionsParkedTerminal         = "sessions.parked_terminal"
	boundarySessionsRollback               = "history.rollback"
)

func systemInvariants() []invariantEntry {
	return []invariantEntry{{
		Key:        "unresolved_history_blocks_every_new_root",
		Why:        "Manual and automatic openings must check the same history within admission. An optional caller condition can only narrow this permission.",
		Boundaries: []string{boundaryRunsAdmission, boundaryGoalsLifecycle},
	}, {
		Key:        "readiness_matches_global_admission",
		Why:        "New RPC and content operations require a live Runtime and the original storage lease. Recovery of one provider can only restrict work that requires it.",
		Boundaries: []string{"health.ready", "runtime.describe", "content.stage", "content.read"},
	}, {
		Key:        "history_evidence_survives_author_changes",
		Why:        "Item evidence and recorded annotations retain their identity when a role changes. A new observation must verify its subject and active source at commit.",
		Boundaries: []string{"sessions.watch", "items.list", "trajectory.list", "feedback.record"},
	}, {
		Key:        "trajectory_preserves_recording_order",
		Why:        "Only timeline entries follow wall time and ID. Trajectory exports keep Runs, Items and model calls in recording order. The last admitted root determines throughRunId even when the clock moves back.",
		Boundaries: []string{"history.export", "trajectory.list"},
	}, {
		Key:        "distribution_management_is_installation_scoped",
		Why:        "Startup reconciles enrolled installations against the local distribution without resetting enablement, manual pins, staged releases, removals or binding choices. Selecting a release from a source the installation does not follow pins it. Management changes apply on the next startup.",
		Boundaries: []string{"plugins.list", "plugins.setManagement", "plugins.select", "plugins.stage", "plugins.track", "plugins.uninstall"},
	}, {
		Key:        "binding_choices_outlive_releases",
		Why:        "Roles and ordered members choose an installation, contribution and accepted contract digest. A new call captures the resolved source. Disappearance or changed authority never selects a substitute or redirects an earlier capture.",
		Boundaries: []string{"bindings.roles", "bindings.choose", "bindings.compositions", "bindings.compose", "bindings.resolve", "plugins.call", "commands.get"},
	}, {
		Key:        "authors_outlive_releases",
		Why:        "A Goal, each Plan version and each Skill proposal name their author by installation, contribution and contract. Another release of that installation continues the work. No other installation decides for a Goal, presents a Plan version it did not write or settles another's proposal. The selected provider writes the next Plan version. Restoring, copying or rolling back a recorded Plan needs no provider.",
		Boundaries: []string{"goals.start", "goals.resume", "runs.respond", "history.restore", "history.fork", "history.rollback", "skills.proposals", "skills.review"},
	}, {
		Key:        "consent_and_opinions_outlive_releases",
		Why:        "Trust in repository hooks covers the directory, rule files, rules and the provider's installation, contribution and contract. A later observation may supersede one by the same author, provider and subject. At commit, ifAbsent rejects a current observation for the same author, provider, subject and position. These identities survive release changes.",
		Boundaries: []string{"hooks.list", "hooks.setTrust", "feedback.record", "trajectory.list"},
	}, {
		Key:        "selection_changes_invalidate_dependent_resources",
		Why:        "A changed effective source invalidates bindings and the catalogs resolved from that role. Neither a replay nor an unchanged selection advances a catalog.",
		Boundaries: []string{"bindings.choose", "plugins.select", "plugins.setEnabled", "runtime.watch"},
	}, {
		Key:        "host_managed_resources_survive_author_withdrawal",
		Why:        "A missing adapter cannot hide a saved configuration, reassign a proposal, prevent a personal library move or forbid clearing an eligible Goal. Actions requiring an original author keep that authority.",
		Boundaries: []string{"providers.list", "skills.library", "skills.setState", "goals.clear", boundaryGoalsLifecycle},
	}, {
		Key:        "declarations_and_current_access_have_distinct_lifetimes",
		Why:        "An installation and release digest identify immutable declarations. Operation eligibility and budget apply only to the current caller and source. Contribution subscriptions lose eligibility when the original source is withdrawn, independently of component presentation.",
		Boundaries: []string{"plugins.release", "plugins.contract", "plugins.configure", "plugins.select", "plugins.setEnabled", "runtime.watch"},
	}, {
		Key:        "skill_proposals_require_a_selected_author",
		Why:        "New tool catalogs and first submissions require the same active learning author. An existing Run retains its tool capture. A recorded proposal retains its original author.",
		Boundaries: []string{"tools.list", "bindings.choose", "skills.proposals", "skills.review", boundaryRunsAdmission},
	}, {
		Key:        "model_catalog_availability_is_operation_scoped",
		Why:        "A missing catalog can reject a provider update or model role selection before acceptance. A probe checks the catalog after acceptance and reports a failed decision. A completed authentication probe reports its own state. Provider and model role changes invalidate models. Session defaults invalidate settings.",
		Boundaries: []string{"providers.list", "providers.update", "providers.test", "models.list", "models.setRole", "commands.get", "runtime.watch"},
	}, {
		Key:        "watched_history_only_grows",
		Why:        "A change names every record that is new or was revised and never takes one away. A change may repeat, and an earlier page may join at any time. Replacing the history ends the watch.",
		Boundaries: []string{"sessions.watch", "sessions.snapshot", "items.list"},
	}, {
		Key:        "context_measures_one_history",
		Why:        "The history ID, selected model, conversation and last answered root request come from one Session snapshot. Only the input count for that request can calibrate the estimate. Until the first answer only the conversation contributes.",
		Boundaries: []string{"sessions.context", boundarySessionsImport, boundarySessionsRollback},
	}, {
		Key:        "assistant_preview_is_first_block_prefix",
		Why:        "An assistant text preview appends a contiguous UTF-8 prefix of the first visible answer block. Interleaved blocks arrive with the committed Item. No text preview is sent when that first block is media.",
		Boundaries: []string{"sessions.watch", "items.list"},
	}, {
		Key:        "component_access_is_composed_by_the_host",
		Why:        "An acquired Use identifies its effective capture. Nested scopes may only narrow their ancestors. Discovery and invocation apply the same resource and host reservations before checking individual targets.",
		Boundaries: []string{"host.acquire", "runtime.describe", "plugins.contract", "plugins.call", "plugins.stream"},
	}, {
		Key:        "model_dispatch_requires_transport_evidence",
		Why:        "A proven unsent request is no model call. A missing acknowledgement or an exited process alone cannot settle an unknown dispatch or permit another root.",
		Boundaries: []string{"modelCalls.get", "runs.get", boundaryRunsRecovery, boundaryRunsAdmission},
	}, {
		Key:        "model_input_respects_the_selected_window",
		Why:        "A compaction threshold can shorten history but cannot refuse a protected message on its own. The selected model's input capacity applies after input contributions even without an output reservation. An oversized final input fails before dispatch with model_input_too_large.",
		Boundaries: []string{"models.list", "runs.get", "modelCalls.get"},
	}, {
		Key:        "moves_invalidate_previous_and_current_membership",
		Why:        "A project or workspace losing a Session must refresh even after the move or deletion. Only a currently matching scope may receive a reference.",
		Boundaries: []string{"runtime.watch", "sessions.update", boundarySessionsDelete, boundarySessionsImport},
	}, {
		Key:        "command_registration_and_delivery_are_distinct",
		Why:        "A recorded refusal settles the key. An unrecorded refusal only describes this attempt. A processing timeout or lost acknowledgement leaves the original command unresolved.",
		Boundaries: []string{"content.stage", "commands.get", "commands.retire"},
	}, {
		Key:        "run_receipts_identify_the_admitted_history",
		Why:        "Run command receipts retain the Session, History, Run and any admitted input Item even after removal. Restoring the same IDs in a new history cannot transfer an earlier admission.",
		Boundaries: []string{"runs.start", "sessions.compact", "runs.steer", "runs.respond", "runs.cancel", "commands.get", boundarySessionsImport, boundarySessionsRollback},
	}, {
		Key:        "admission_retains_each_attachment",
		Why:        "Each attachment of an admitted input remains readable after upload expiry, before and after Item publication, even if another attachment is damaged. Removing the Run or replacing the history retires those references.",
		Boundaries: []string{"runs.start", "runs.steer", "runs.respond", "inputs.get", "items.get", "content.read", boundarySessionsRollback, boundarySessionsDelete, boundarySessionsImport},
	}, {
		Key:        "requested_compaction_is_a_run",
		Why:        "A compaction that someone asks for opens a Run of its own. Its summary and its end commit together. When it is stopped or fails, the conversation stays as it was.",
		Boundaries: []string{"sessions.compact", "sessions.watch", "runs.get", "runs.cancel"},
	}, {
		Key:        "receipt_verification_is_independent_of_disclosure",
		Why:        "The original provider alone can prove a dispatched command. A withdrawn installation or a host checking another component can attest the decision without obtaining its body or permission to dispatch.",
		Boundaries: []string{"commands.get", "plugins.call", "plugins.stream"},
	}, {
		Key:        "model_calls_are_never_imported",
		Why:        "History keeps what its Runs used and how long they worked. The model calls counted by localCallsUsed remain with the store that made them.",
		Boundaries: []string{"runs.get", boundarySessionsImport, "usage.report"},
	}, {
		Key: "session_has_at_most_one_open_run",
		Why: "Two concurrently-appending Runs would interleave one session's history, " +
			"and the second would read a transcript the first had not finished writing.",
		Boundaries: []string{boundaryRunsAdmission, boundaryRunsegmentOpening},
	}, {
		Key: "terminal_run_explains_how_it_ended",
		Why: "A Run row that claims a terminal state without the outcome — and, when " +
			"that outcome is a failure, the failure itself — cannot answer why the run " +
			"ended, and no later write will supply it.",
		Boundaries: []string{boundaryRunsegmentEvent, boundaryRunsRecovery, boundarySessionsImport},
	}, {
		Key: "run_capabilities_are_immutable",
		Why: "A Run may exercise only the optional behavior enabled at admission. If " +
			"a later segment could restate it, continuation and subscription checks would " +
			"no longer describe the same Run.",
		Boundaries: []string{boundaryRunsAdmission},
	}, {
		Key: "parked_tree_has_exactly_one_open_interrupt_set",
		Why: "A Run tree parked without one complete pending set cannot be resumed " +
			"atomically; clients would observe only part of a barrier that can never move.",
		Boundaries: []string{boundaryRunsegmentEvent, boundaryRunsRecovery},
	}, {
		Key: "parked_continuation_restates_no_run_fact",
		Why: "A continuation names the parked Runs and the Items it awaits, and nothing " +
			"they own. Run model, accounting, lineage, Goal incarnation and capabilities, " +
			"and each Item's occurrence, Tool invocation and Question, are read from their " +
			"owners, so a resume or teardown cannot write a second version.",
		Boundaries: []string{
			boundaryRunsegmentOpening,
			boundaryRunsegmentEvent,
			boundaryRunsegmentWaitingSubtreeCancel,
			boundaryRunsRecovery,
			boundarySessionsParkedTerminal,
		},
	}, {
		Key: "dropped_run_leaves_nothing_behind",
		Why: "A dropped Run's items, interrupts, checkpoints and admission slot must " +
			"go with it, or the session keeps an invisible run holding its only slot.",
		Boundaries: []string{boundarySessionsRollback, boundarySessionsDelete},
	}, {
		Key: "imported_session_keeps_its_identity",
		Why: "Import is restore, not copy: an artifact must come back under the id it " +
			"was exported with, or its runs and items reference a session that is gone.",
		Boundaries: []string{boundarySessionsImport},
	}, {
		Key: "goal_never_outlives_its_session",
		Why: "A goal is session-owned. One that survives its session's deletion or " +
			"rollback would keep driving runs toward an objective nobody can see or stop.",
		Boundaries: []string{boundaryGoalsLifecycle, boundarySessionsDelete, boundarySessionsRollback},
	}}
}
