package delivery

import (
	"reflect"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const feedbackCreate Name = "feedback.record"

func registerFeedback(registry *Registry) {
	registry.command(MethodMeta{
		Name: feedbackCreate, GoName: "RecordFeedback", Errors: []protocol.ProblemKind{protocol.ErrSourceChanged, protocol.ErrSourceUnsettled, protocol.ErrLocationInvalid, protocol.ErrPluginRefused, protocol.ErrWorkflowUnavailable, protocol.ErrNotFound, protocol.ErrHistoryChanged}, Result: reflect.TypeFor[*protocol.Annotation](),
	}, atomicReplay((*Handler).commitFeedback))
}
