package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	corechat "github.com/Tangerg/scope/core/chat"
)

// modelCall is the conversation's call in progress with what its answer has
// shown so far.
type modelCall struct {
	id        string
	text      *openText
	reasoning *openText
}

func (m *modelCall) clone() *modelCall {
	if m == nil {
		return nil
	}
	return &modelCall{id: m.id, text: m.text.clone(), reasoning: m.reasoning.clone()}
}

func (r *reducer) startModelCall(started ModelCallStarted) (reduction, error) {
	if err := modelcall.ValidateID(started.CallID); err != nil {
		return reduction{}, fmt.Errorf("%w: model call start: %w", errExecutorContract, err)
	}
	if r.modelCall != nil {
		return reduction{}, fmt.Errorf("%w: model call %q started before %q ended", errExecutorContract, started.CallID, r.modelCall.id)
	}
	r.modelCall = &modelCall{id: started.CallID}
	if !started.Opening && len(started.Inputs) == 0 {
		return reduction{}, nil
	}
	if !r.cfg.Opened.Lineage().IsRoot() {
		return reduction{}, fmt.Errorf("%w: only the root Run receives user input", errExecutorContract)
	}
	out := r.durable()
	dispatch := InputDispatch{CallID: started.CallID, Opening: started.Opening}
	for index, input := range started.Inputs {
		// Resume created its Item at acceptance; a Steer Item appears when applied.
		if steer, ok := input.(PreparedSteer); ok {
			item, err := transcript.NewUserMessage(r.itemIdentity(steer.itemID, r.now()), transcript.UserInputSteer, steer.input)
			if err != nil {
				return reduction{}, fmt.Errorf("%w: applied steer Item: %w", errExecutorContract, err)
			}
			out.completeItem(ItemWrite{item: item})
		}
		message, err := MaterializeUserMessage(input.Input())
		if err != nil {
			return reduction{}, fmt.Errorf("%w: applied user input %d: %w", errExecutorContract, index, err)
		}
		out.commit.ConversationMessages = append(out.commit.ConversationMessages, message)
		dispatch.Items = append(dispatch.Items, input.ItemID())
	}
	out.commit.InputDispatch = &dispatch
	return out, nil
}

func (r *reducer) completeModelCall(completed ModelCallCompleted) (reduction, error) {
	if err := r.requireModelCall(completed.CallID); err != nil {
		return reduction{}, err
	}
	out := r.durable()
	if message := completed.Message; message != nil {
		if err := r.completeModelMessage(&out, *message); err != nil {
			return reduction{}, fmt.Errorf("%w: model call completion: %w", errExecutorContract, err)
		}
		if r.cfg.Opened.Lineage().IsRoot() {
			out.commit.ConversationMessages = []corechat.Message{message.Clone()}
		}
	}
	return out, r.endModelCall(&out, ModelObservation{})
}

func (r *reducer) failModelCall(failed ModelCallFailed) (reduction, error) {
	if err := r.requireModelCall(failed.CallID); err != nil {
		return reduction{}, err
	}
	out := r.durable()
	return out, r.endModelCall(&out, failed.Observation)
}

func (r *reducer) requireModelCall(id string) error {
	if r.modelCall == nil || r.modelCall.id != id {
		return fmt.Errorf("%w: model call %q ended without a start", errExecutorContract, id)
	}
	return nil
}

// endModelCall closes the call in progress. What it had shown stays when no
// message replaced it.
func (r *reducer) endModelCall(out *reduction, observed ModelObservation) error {
	call := r.modelCall
	if call == nil {
		return nil
	}
	r.modelCall = nil
	for _, visible := range []struct {
		text      string
		stream    *openText
		construct func(transcript.ItemIdentity, string) (transcript.Item, error)
	}{
		{observed.Reasoning, call.reasoning, transcript.NewIncompleteReasoning},
		{observed.Text, call.text, transcript.NewIncompleteAgentMessage},
	} {
		if visible.text == "" && visible.stream != nil {
			visible.text = visible.stream.text()
		}
		if visible.text == "" {
			continue
		}
		stream, err := r.openTextStream(visible.stream)
		if err != nil {
			return fmt.Errorf("%w: retain an unfinished answer: %w", errReducerInvariant, err)
		}
		item, err := visible.construct(stream.itemIdentity(), visible.text)
		if err != nil {
			return fmt.Errorf("%w: retain an unfinished answer: %w", errReducerInvariant, err)
		}
		out.completeItem(ItemWrite{item: item})
	}
	return nil
}
