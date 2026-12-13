package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var safetyClasses = wireVocabulary[tool.SafetyClass, protocol.SafetyClass]{
	{"", ""},
	{tool.SafetyClassSafe, protocol.SafetyClassSafe},
	{tool.SafetyClassWrite, protocol.SafetyClassWrite},
	{tool.SafetyClassExec, protocol.SafetyClassExec},
	{tool.SafetyClassNetwork, protocol.SafetyClassNetwork},
}

var approvalCauses = wireVocabulary[approval.PromptCause, protocol.ApprovalCause]{
	{approval.PromptHook, protocol.ApprovalCauseHook},
	{approval.PromptWorkspaceWrite, protocol.ApprovalCauseWorkspaceWrite},
	{approval.PromptWorkspaceCommand, protocol.ApprovalCauseWorkspaceCommand},
	{approval.PromptNetworkAccess, protocol.ApprovalCauseNetworkAccess},
	{approval.PromptExternalTool, protocol.ApprovalCauseExternalTool},
	{approval.PromptOutsideWorkspace, protocol.ApprovalCauseOutsideWorkspace},
	{approval.PromptUnknownMutation, protocol.ApprovalCauseUnknownMutation},
	{approval.PromptCatastrophicCommand, protocol.ApprovalCauseCatastrophicCommand},
	{approval.PromptScriptTools, protocol.ApprovalCauseScriptTools},
}

var approvalRisks = wireVocabulary[approval.RiskLevel, protocol.ApprovalRisk]{
	{approval.RiskLow, protocol.ApprovalRiskLow},
	{approval.RiskMedium, protocol.ApprovalRiskMedium},
	{approval.RiskHigh, protocol.ApprovalRiskHigh},
}
