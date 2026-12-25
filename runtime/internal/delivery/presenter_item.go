package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var messagePhases = wireVocabulary[transcript.MessagePhase, protocol.MessagePhase]{
	{transcript.MessageCommentary, protocol.MessagePhaseCommentary},
	{transcript.MessageFinalAnswer, protocol.MessagePhaseFinalAnswer},
}
