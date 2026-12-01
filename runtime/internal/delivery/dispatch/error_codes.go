package dispatch

const (
	codeInvalidRequest         = -32600
	codeMethodNotFound         = -32601
	codeInvalidParams          = -32602
	codeInternalError          = -32603
	codeProviderError          = -32001
	codeSessionNotFound        = -32002
	codeRunNotFound            = -32003
	codeItemNotFound           = -32004
	codeWorkspaceUnavailable   = -32005
	codeCapabilityNotNeg       = -32006
	codeCheckpointUnavail      = -32009
	codeUnsupportedMime        = -32011
	codePathOutsideRoot        = -32013
	codeInterruptNotOpen       = -32014
	codeInvalidProtocolVersion = -32016
	codeVCSUnavailable         = -32017
	codeSessionBusy            = -32018
	codeRevisionConflict       = -32019
	codeIdempotencyConflict    = -32020
	codeIdempotencyInProgress  = -32021
	// -32007 / -32008 / -32010 / -32012 / -32015 are retired and never reused.
	codeRunNotRoot                      = -32022
	codeSessionHasActiveRun             = -32023
	codeRunWaiting                      = -32024
	codeRunFinished                     = -32025
	codeStaleSegment                    = -32026
	codeReplayCursorInvalid             = -32027
	codeReplayUnavailable               = -32028
	codeMCPServerNotFound               = -32029
	codeMCPServerExists                 = -32030
	codeMCPServerDisabled               = -32031
	codeMCPAuthorizationAttemptNotFound = -32032
	codeIdempotencyStoreMismatch        = -32033
	codeSkillNotFound                   = -32034
	codeSkillUnavailable                = -32035
	codeCheckpointConflict              = -32037
	codePromptSourceTooLarge            = -32038
	codeExportTooLarge                  = -32039
	codePluginNotFound                  = -32040
	codePluginInUse                     = -32041
	codePluginDisabled                  = -32042
	codePluginStale                     = -32043
	codeMCPOwnedByInstallation          = -32044
	codePluginUnavailable               = -32045
	codePluginChanged                   = -32046
	codePluginCommandRetired            = -32047
	codeProjectNotFound                 = -32048
	codePromptRejected                  = -32049
	codeWorkspaceFileNotFound           = -32050
	codeShellNotFound                   = -32051
)
