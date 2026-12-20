package protocol

import "errors"

type RPCFailureData struct {
	Problem         ProblemData `json:"problem"`
	RecordedOutcome bool        `json:"recordedOutcome,omitzero"`
}

type ProblemData struct {
	Type                 string                  `json:"type"`
	Detail               string                  `json:"detail,omitempty"`
	DocURL               string                  `json:"docUrl,omitempty"`
	RetryAfterSeconds    int                     `json:"retryAfterSeconds,omitzero"`
	RequiredCapabilities []CapabilityRequirement `json:"requiredCapabilities,omitempty"`
	Errors               []FieldError            `json:"errors,omitempty"`
}

//flame:enum
type RecoveryAction string

const (
	RecoveryRefetch        RecoveryAction = "refetch"
	RecoveryColdRecover    RecoveryAction = "coldRecover"
	RecoveryResubscribe    RecoveryAction = "resubscribe"
	RecoveryReauthenticate RecoveryAction = "reauthenticate"
	RecoveryWaitRetryAfter RecoveryAction = "waitRetryAfter"
	RecoveryPromptUser     RecoveryAction = "promptUser"
	RecoveryStop           RecoveryAction = "stop"
)

func (r RecoveryAction) Valid() bool {
	switch r {
	case RecoveryRefetch,
		RecoveryColdRecover,
		RecoveryResubscribe,
		RecoveryReauthenticate,
		RecoveryWaitRetryAfter,
		RecoveryPromptUser,
		RecoveryStop:
		return true
	default:
		return false
	}
}

//flame:enum
type CapabilityRequirementType string

const (
	RequirementFeature       CapabilityRequirementType = "feature"
	RequirementInterruptType CapabilityRequirementType = "interruptType"
	RequirementRuntimeTopic  CapabilityRequirementType = "runtimeTopic"
)

type CapabilityRequirement struct {
	Type CapabilityRequirementType `json:"type"`
	Name string                    `json:"name"`
}

type FieldError struct {
	Field  string `json:"field"`
	Detail string `json:"detail"`
}

const (
	ProblemInvalidRequest      = "invalid_request"
	ProblemInternalError       = "internal_error"
	ProblemAgentStuck          = "agent_stuck"
	ProblemRateLimited         = "rate_limited"
	ProblemInvalidCredentials  = "invalid_credentials"
	ProblemTimeout             = "timeout"
	ProblemProviderUnavailable = "provider_unavailable"
	ProblemProviderRejected    = "provider_rejected"
	ProblemModelCallLimit      = "model_call_limit"
	ProblemToolRejected        = "tool_rejected"
	ProblemToolFailed          = "tool_failed"
	ProblemToolCanceled        = "tool_canceled"
	ProblemChildRunCanceled    = "child_run_canceled"
)

var (
	ErrInvalidRequest                  = errors.New(ProblemInvalidRequest)
	ErrInternalError                   = errors.New(ProblemInternalError)
	ErrMethodNotFound                  = errors.New("method_not_found")
	ErrInvalidParams                   = errors.New("invalid_params")
	ErrRunStopping                     = errors.New("run_stopping")
	ErrRunNotCancellable               = errors.New("run_not_cancellable")
	ErrNotResumable                    = errors.New("not_resumable")
	ErrTriggerBlocked                  = errors.New("trigger_blocked")
	ErrBudgetExceeded                  = errors.New("budget_exceeded")
	ErrInputInvalid                    = errors.New("input_invalid")
	ErrEditForbidden                   = errors.New("edit_forbidden")
	ErrRememberForbidden               = errors.New("remember_forbidden")
	ErrProposalChanged                 = errors.New("proposal_changed")
	ErrAnswersIncomplete               = errors.New("answers_incomplete")
	ErrAnswerInvalid                   = errors.New("answer_invalid")
	ErrPreviewExpired                  = errors.New("preview_expired")
	ErrPreviewChanged                  = errors.New("preview_changed")
	ErrRequestClosed                   = errors.New("request_closed")
	ErrConditionStale                  = errors.New("condition_stale")
	ErrModeForbidden                   = errors.New("mode_forbidden")
	ErrModelUnavailable                = errors.New("model_unavailable")
	ErrProviderError                   = errors.New("provider_error")
	ErrSessionNotFound                 = errors.New("session_not_found")
	ErrShellNotFound                   = errors.New("shell_not_found")
	ErrProjectNotFound                 = errors.New("project_not_found")
	ErrRunNotFound                     = errors.New("run_not_found")
	ErrItemNotCommitted                = errors.New("item_not_committed")
	ErrResultUnavailable               = errors.New("result_unavailable")
	ErrItemNotFound                    = errors.New("item_not_found")
	ErrRangeInvalid                    = errors.New("range_invalid")
	ErrInputUnavailable                = errors.New("input_unavailable")
	ErrHistoryChanged                  = errors.New("history_changed")
	ErrPlanUnavailable                 = errors.New("plan_unavailable")
	ErrBindingInvalid                  = errors.New("binding_invalid")
	ErrBindingLocked                   = errors.New("binding_locked")
	ErrIsolationUnavailable            = errors.New("isolation_unavailable")
	ErrWorkspaceUnavailable            = errors.New("workspace_unavailable")
	ErrWorkspaceFileNotFound           = errors.New("workspace_file_not_found")
	ErrCapabilityNotNeg                = errors.New("capability_unavailable")
	ErrCheckpointUnavailable           = errors.New("checkpoint_unavailable")
	ErrCheckpointConflict              = errors.New("checkpoint_conflict")
	ErrPromptSourceTooLarge            = errors.New("prompt_source_too_large")
	ErrPromptRejected                  = errors.New("prompt_rejected")
	ErrUnsupportedMime                 = errors.New("unsupported_mime")
	ErrRuleInvalid                     = errors.New("rule_invalid")
	ErrRuleConflict                    = errors.New("rule_conflict")
	ErrDiagnosticForbidden             = errors.New("diagnostic_forbidden")
	ErrPathForbidden                   = errors.New("path_forbidden")
	ErrInterruptNotOpen                = errors.New("interrupt_not_open")
	ErrRunNotRoot                      = errors.New("run_not_root")
	ErrRunWaiting                      = errors.New("run_waiting")
	ErrRunFinished                     = errors.New("run_finished")
	ErrStaleSegment                    = errors.New("stale_segment")
	ErrReplayCursorInvalid             = errors.New("cursor_invalid")
	ErrReplayUnavailable               = errors.New("cursor_expired")
	ErrMCPServerNotFound               = errors.New("mcp_server_not_found")
	ErrSkillNotFound                   = errors.New("skill_not_found")
	ErrSkillUnavailable                = errors.New("skill_unavailable")
	ErrMCPServerAlreadyExists          = errors.New("mcp_server_already_exists")
	ErrMCPServerDisabled               = errors.New("mcp_server_disabled")
	ErrMCPAuthorizationAttemptNotFound = errors.New("mcp_authorization_attempt_not_found")
	ErrRevisionMismatch                = errors.New("revision_mismatch")
	ErrVcsUnavailable                  = errors.New("vcs_unavailable")
	ErrMaintenancePending              = errors.New("maintenance_pending")
	ErrSessionBusy                     = errors.New("session_busy")
	ErrRevisionConflict                = errors.New("version_conflict")
	ErrDispatchUnconfirmed             = errors.New("dispatch_unconfirmed")
	ErrIdempotencyConflict             = errors.New("key_conflict")
	ErrIdempotencyInProgress           = errors.New("command_processing")
	ErrIdempotencyStoreMismatch        = errors.New("scope_mismatch")
)

var (
	ErrPluginUnavailable      = errors.New("plugin_unavailable")
	ErrPluginNotFound         = errors.New("plugin_not_found")
	ErrPluginInUse            = errors.New("plugin_in_use")
	ErrPluginDisabled         = errors.New("plugin_disabled")
	ErrSourceChanged          = errors.New("source_changed")
	ErrAudienceForbidden      = errors.New("audience_forbidden")
	ErrReleaseUnavailable     = errors.New("release_unavailable")
	ErrContractInvalid        = errors.New("contract_invalid")
	ErrPluginCommandRetired   = errors.New("command_retired")
	ErrMCPOwnedByInstallation = errors.New("mcp_owned_by_installation")
	ErrPluginChanged          = errors.New("plugin_changed")
)
