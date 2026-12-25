package protocol

import (
	"encoding/json/jsontext"
)

type FieldError struct {
	Field  jsontext.Pointer
	Detail string
}

const (
	ProblemInvalidRequest      = "invalid_request"
	ProblemInternalError       = "internal"
	ProblemAgentStuck          = "agent_stuck"
	ProblemRateLimited         = "rate_limited"
	ProblemInvalidCredentials  = "invalid_credentials"
	ProblemInsufficientBalance = "insufficient_balance"
	ProblemTimeout             = "timeout"
	ProblemProviderUnavailable = "provider_unavailable"
	ProblemProviderRejected    = "provider_rejected"
	ProblemReplyInterrupted    = "reply_interrupted"
	ProblemModelCallLimit      = "model_call_limit"
	ProblemIncompleteOutput    = "incomplete_output"
	ProblemToolRejected        = "tool_rejected"
	ProblemToolFailed          = "tool_failed"
	ProblemToolCanceled        = "tool_canceled"
	ProblemChildRunCanceled    = "child_run_canceled"
	// An action ended, and nobody can tell anymore whether it took effect.
	ProblemOutcomeUnknown = "outcome_unknown"
)

type ProblemKind string

func (kind ProblemKind) Code() string  { return string(kind) }
func (kind ProblemKind) Error() string { return kind.Code() }

const (
	ErrParseError            = ProblemKind("parse_error")
	ErrInvalidRequest        = ProblemKind(ProblemInvalidRequest)
	ErrMethodNotFound        = ProblemKind("method_not_found")
	ErrInvalidParams         = ProblemKind("invalid_params")
	ErrInternal              = ProblemKind(ProblemInternalError)
	ErrUnauthenticated       = ProblemKind("unauthenticated")
	ErrForbidden             = ProblemKind("forbidden")
	ErrNotFound              = ProblemKind("not_found")
	ErrAudienceForbidden     = ProblemKind("audience_forbidden")
	ErrLookupForbidden       = ProblemKind("lookup_forbidden")
	ErrRevisionMismatch      = ProblemKind("revision_mismatch")
	ErrScopeMismatch         = ProblemKind("scope_mismatch")
	ErrCapabilityUnavailable = ProblemKind("capability_unavailable")
	ErrDeliveryMismatch      = ProblemKind("delivery_mismatch")
	ErrKeyConflict           = ProblemKind("key_conflict")
	ErrCommandProcessing     = ProblemKind("command_processing")
	ErrCommandRetired        = ProblemKind("command_retired")
	ErrDispatchUnconfirmed   = ProblemKind("dispatch_unconfirmed")
	ErrVersionConflict       = ProblemKind("version_conflict")
	ErrConditionStale        = ProblemKind("condition_stale")
	ErrPreviewExpired        = ProblemKind("preview_expired")
	ErrPreviewChanged        = ProblemKind("preview_changed")
	ErrCursorInvalid         = ProblemKind("cursor_invalid")
	ErrCursorExpired         = ProblemKind("cursor_expired")
	ErrHistoryChanged        = ProblemKind("history_changed")
	ErrAccessChanged         = ProblemKind("access_changed")
	ErrTooLarge              = ProblemKind("too_large")
	ErrQuotaExceeded         = ProblemKind("quota_exceeded")
	ErrRateLimited           = ProblemKind(ProblemRateLimited)
	ErrOperationLimited      = ProblemKind("operation_limited")
	ErrSlowConsumer          = ProblemKind("slow_consumer")
	ErrUnavailable           = ProblemKind("unavailable")
	ErrDeadline              = ProblemKind("deadline")
	ErrInterrupted           = ProblemKind("interrupted")
	ErrOutcomeUnknown        = ProblemKind(ProblemOutcomeUnknown)
	ErrAnswerInvalid         = ProblemKind("answer_invalid")
	ErrAnswersIncomplete     = ProblemKind("answers_incomplete")
	ErrArchiveInvalid        = ProblemKind("archive_invalid")
	ErrArchiveRevision       = ProblemKind("archive_revision")
	ErrAssetForbidden        = ProblemKind("asset_forbidden")
	ErrAuthExpired           = ProblemKind("auth_expired")
	ErrAuthInProgress        = ProblemKind("auth_in_progress")
	ErrAuthUnsupported       = ProblemKind("auth_unsupported")
	ErrBindingInvalid        = ProblemKind("binding_invalid")
	ErrBindingLocked         = ProblemKind("binding_locked")
	ErrBindingStale          = ProblemKind("binding_stale")
	ErrBoundaryInvalid       = ProblemKind("boundary_invalid")
	ErrBudgetExceeded        = ProblemKind("budget_exceeded")
	ErrCatalogUnavailable    = ProblemKind("catalog_unavailable")
	ErrChangeInvalid         = ProblemKind("change_invalid")
	ErrComponentInvalid      = ProblemKind("component_invalid")
	ErrCompositionInvalid    = ProblemKind("composition_invalid")
	ErrConfigInvalid         = ProblemKind("config_invalid")
	ErrConnectorUnavailable  = ProblemKind("connector_unavailable")
	ErrContentGone           = ProblemKind("content_gone")
	ErrContractInvalid       = ProblemKind("contract_invalid")
	ErrDependencyInUse       = ProblemKind("dependency_in_use")
	ErrDependencyMissing     = ProblemKind("dependency_missing")
	ErrDiagnosticForbidden   = ProblemKind("diagnostic_forbidden")
	ErrEditForbidden         = ProblemKind("edit_forbidden")
	ErrEffectUnresolved      = ProblemKind("effect_unresolved")
	ErrEmbeddingIncompatible = ProblemKind("embedding_incompatible")
	ErrEndpointForbidden     = ProblemKind("endpoint_forbidden")
	ErrExportTooLarge        = ProblemKind("export_too_large")
	ErrGoalExists            = ProblemKind("goal_exists")
	ErrGoalLocked            = ProblemKind("goal_locked")
	ErrGoalStale             = ProblemKind("goal_stale")
	ErrGrantRequired         = ProblemKind("grant_required")
	ErrHooksInvalid          = ProblemKind("hooks_invalid")
	ErrIdentityConflict      = ProblemKind("identity_conflict")
	ErrInputInvalid          = ProblemKind("input_invalid")
	ErrInputUnavailable      = ProblemKind("input_unavailable")
	ErrIsolationUnavailable  = ProblemKind("isolation_unavailable")
	ErrItemNotCommitted      = ProblemKind("item_not_committed")
	ErrLaunchForbidden       = ProblemKind("launch_forbidden")
	ErrLocaleMissing         = ProblemKind("locale_missing")
	ErrLocationInvalid       = ProblemKind("location_invalid")
	ErrMaintenancePending    = ProblemKind("maintenance_pending")
	ErrMediaUnsupported      = ProblemKind("media_unsupported")
	ErrModeForbidden         = ProblemKind("mode_forbidden")
	ErrModelUnavailable      = ProblemKind("model_unavailable")
	ErrNotResumable          = ProblemKind("not_resumable")
	ErrOffsetInvalid         = ProblemKind("offset_invalid")
	ErrOperationUnknown      = ProblemKind("operation_unknown")
	ErrOutputReleased        = ProblemKind("output_released")
	ErrPackageInvalid        = ProblemKind("package_invalid")
	ErrPathForbidden         = ProblemKind("path_forbidden")
	ErrPlanUnavailable       = ProblemKind("plan_unavailable")
	ErrPluginInUse           = ProblemKind("plugin_in_use")
	ErrPluginRefused         = ProblemKind(PluginRefused)
	ErrPluginUnavailable     = ProblemKind("plugin_unavailable")
	ErrPolicyInvalid         = ProblemKind("policy_invalid")
	ErrPromptSourceTooLarge  = ProblemKind("prompt_source_too_large")
	ErrProposalChanged       = ProblemKind("proposal_changed")
	ErrRangeInvalid          = ProblemKind("range_invalid")
	ErrRealmInvalid          = ProblemKind("realm_invalid")
	ErrRecoveryRequired      = ProblemKind("recovery_required")
	ErrReleaseUnavailable    = ProblemKind("release_unavailable")
	ErrRememberForbidden     = ProblemKind("remember_forbidden")
	ErrRendererUnavailable   = ProblemKind("renderer_unavailable")
	ErrRequestClosed         = ProblemKind("request_closed")
	ErrResultUnavailable     = ProblemKind("result_unavailable")
	ErrRoleInvalid           = ProblemKind("role_invalid")
	ErrRuleConflict          = ProblemKind("rule_conflict")
	ErrRuleInvalid           = ProblemKind("rule_invalid")
	ErrRunFinished           = ProblemKind("run_finished")
	ErrRunStopping           = ProblemKind("run_stopping")
	ErrRunWaiting            = ProblemKind("run_waiting")
	ErrSecretInvalid         = ProblemKind("secret_invalid")
	ErrServerBusy            = ProblemKind("server_busy")
	ErrServerDisabled        = ProblemKind("server_disabled")
	ErrServerExists          = ProblemKind("server_exists")
	ErrServerManaged         = ProblemKind("server_managed")
	ErrSessionBusy           = ProblemKind("session_busy")
	ErrShellRunning          = ProblemKind("shell_running")
	ErrSourceChanged         = ProblemKind("source_changed")
	ErrSourceUnsettled       = ProblemKind("source_unsettled")
	ErrSourceUntrusted       = ProblemKind("source_untrusted")
	ErrTargetInvalid         = ProblemKind("target_invalid")
	ErrTaskConflict          = ProblemKind("task_conflict")
	ErrTaskInUse             = ProblemKind("task_in_use")
	ErrTaskNotReady          = ProblemKind("task_not_ready")
	ErrTestForbidden         = ProblemKind("test_forbidden")
	ErrTopicInvalid          = ProblemKind("topic_invalid")
	ErrTriggerBlocked        = ProblemKind("trigger_blocked")
	ErrVcsUnavailable        = ProblemKind("vcs_unavailable")
	ErrWorkflowRefused       = ProblemKind("workflow_refused")
	ErrWorkflowUnavailable   = ProblemKind("workflow_unavailable")
	ErrWorkspaceChanged      = ProblemKind("workspace_changed")
	ErrWorkspaceUnavailable  = ProblemKind("workspace_unavailable")
)
