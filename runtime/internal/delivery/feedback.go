package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const feedbackCreate Name = "feedback.record"

func registerFeedback(registry *Registry) {
	registry.command[*protocol.Annotation](MethodMeta{
		Name: feedbackCreate, GoName: "RecordFeedback", Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrSourceUnsettled, protocol.ErrLocationInvalid, protocol.ErrPluginRefused, protocol.ErrNotFound, protocol.ErrHistoryChanged},
	}, atomicReplay((*Handler).commitFeedback))
}
