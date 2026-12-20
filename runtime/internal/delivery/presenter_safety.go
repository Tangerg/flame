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
