package delivery

import (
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

func presentApprovalRisk(risk tool.RiskLevel) protocol.ApprovalRisk {
	switch risk {
	case "":
		return ""
	case tool.RiskLow:
		return protocol.ApprovalRiskLow
	case tool.RiskMedium:
		return protocol.ApprovalRiskMedium
	case tool.RiskHigh:
		return protocol.ApprovalRiskHigh
	default:
		panic("delivery: unknown tool risk level")
	}
}
