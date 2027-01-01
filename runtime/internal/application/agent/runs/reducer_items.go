package runs

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/media"
)

// Only the pump's ordered deltas append to these buffers. Staging a
// completion can read or drop a stream without changing the live answer.
type openText struct {
	identity transcript.ItemIdentity
	content  strings.Builder
}

func (r *reducer) itemIdentity(id identity.ItemID) transcript.ItemIdentity {
	return transcript.ItemIdentity{
		SessionID:  r.cfg.Opened.SessionID(),
		RunID:      r.cfg.Opened.ID(),
		ItemID:     id,
		OccurredAt: r.now(),
	}
}

func (r *reducer) textIdentity(stream *openText) transcript.ItemIdentity {
	if stream != nil {
		return stream.identity
	}
	return r.itemIdentity(NewItemID())
}

// Text and reasoning may interleave. Both survive an interrupted answer,
// but only assistant text is public during a model call.
func (r *reducer) stream(payload executorPayload) (previewText, error) {
	switch e := payload.(type) {
	case MessageDelta:
		if r.modelCall.id == "" || e.Text == "" {
			return previewText{}, nil
		}
		if err := r.appendStreamedText(&r.modelCall.text, e.Text); err != nil {
			return previewText{}, err
		}
		return previewText{item: r.modelCall.text.identity.ItemID, channel: PreviewText, text: e.Text}, nil
	case ReasoningDelta:
		if r.modelCall.id == "" || e.Text == "" {
			return previewText{}, nil
		}
		return previewText{}, r.appendStreamedText(&r.modelCall.reasoning, e.Text)
	case ToolOutputDelta:
		ref, ok := r.tools[e.CallID]
		if !ok {
			return previewText{}, fmt.Errorf("%w: output for unopened tool call %q", errExecutorContract, e.CallID)
		}
		if e.Text == "" {
			return previewText{}, fmt.Errorf("%w: empty tool output delta", errExecutorContract)
		}
		return previewText{item: ref.item.ID(), channel: PreviewOutput, text: e.Text}, nil
	default:
		return previewText{}, fmt.Errorf("runs: %T requires a commit receipt", payload)
	}
}

func (r *reducer) appendStreamedText(slot **openText, text string) error {
	if *slot == nil {
		item := r.itemIdentity(NewItemID())
		if err := item.Validate(); err != nil {
			return fmt.Errorf("%w: append model output: %w", errReducerInvariant, err)
		}
		*slot = &openText{identity: item}
	}
	(*slot).content.WriteString(text)
	return nil
}

func (r *reducer) completeModelMessage(out *reduction, message chat.Message) error {
	if message.Role != chat.RoleAssistant {
		return fmt.Errorf("completed message role is %q, want %q", message.Role, chat.RoleAssistant)
	}
	if err := message.Validate(); err != nil {
		return err
	}

	var reasoning []string
	phase := transcript.MessageFinalAnswer
	content := make([]transcript.ContentBlock, 0, len(message.Parts))
	for index, part := range message.Parts {
		switch part.Kind {
		case chat.PartText, chat.PartRefusal:
			content = append(content, transcript.ContentBlock{Kind: transcript.TextContent, Text: part.Text, Citations: part.Citations})
		case chat.PartReasoning:
			reasoning = append(reasoning, part.Text)
		case chat.PartMedia:
			content = append(content, assistantMediaBlock(part.Media))
		case chat.PartToolCall:
			phase = transcript.MessageCommentary
		default:
			return fmt.Errorf("part[%d]: unsupported assistant part kind %q", index, part.Kind)
		}
	}

	if text := strings.Join(reasoning, ""); text != "" {
		item, err := transcript.NewReasoning(r.textIdentity(r.modelCall.reasoning), text, false)
		if err != nil {
			return err
		}
		r.modelCall.reasoning = nil
		out.completeItem(ItemWrite{item: item})
	}
	if len(content) > 0 {
		item, err := transcript.NewAgentMessage(r.textIdentity(r.modelCall.text), phase, content)
		if err != nil {
			return err
		}
		r.modelCall.text = nil
		out.completeItem(ItemWrite{item: item})
	}
	return nil
}

func assistantMediaBlock(value *media.Media) transcript.ContentBlock {
	kind := value.Type()
	label := string(kind)
	if label == "" {
		label = "Media"
	}
	switch value.Source.Kind {
	case media.SourceURI:
		return transcript.ContentBlock{Kind: transcript.ReferenceContent, Label: label, Text: value.Source.URI}
	case media.SourceReference:
		return transcript.ContentBlock{Kind: transcript.ReferenceContent, Label: label, Text: value.Source.Ref}
	}
	if kind.TopLevel() == media.TopLevelImage {
		return transcript.ContentBlock{Kind: transcript.ImageContent, MediaType: string(kind), Bytes: value.Source.Bytes}
	}
	if kind != "" {
		return transcript.ContentBlock{Kind: transcript.AttachmentContent, MediaType: string(kind), Bytes: value.Source.Bytes}
	}
	return transcript.ContentBlock{Kind: transcript.AttachmentContent, MediaType: "application/octet-stream", Bytes: value.Source.Bytes}
}

func (r *reducer) admitToolStart(e ToolCallStarted) error {
	if err := ValidateInvocation(e.CallID); err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(e.ToolName) == "" || e.ToolName != strings.TrimSpace(e.ToolName):
		return errors.New("tool name is required")
	case e.ModelCallSequence == 0:
		return errors.New("tool call requires a model call sequence")
	}
	if err := validateToolCallSource(e.SourceCallID, e.Effect); err != nil {
		return err
	}
	if _, duplicate := r.toolCallIDs[e.CallID]; duplicate {
		return fmt.Errorf("tool call %q started more than once", e.CallID)
	}
	position := toolPosition{modelCallSequence: e.ModelCallSequence, toolCallIndex: e.ToolCallIndex}
	if existing, duplicate := r.toolPositions[position]; duplicate {
		return fmt.Errorf("tool call %q repeats model call %d tool call index %d already owned by %q", e.CallID, e.ModelCallSequence, e.ToolCallIndex, existing)
	}
	return nil
}

func (r *reducer) openToolCall(e ToolCallStarted) (*openTool, error) {
	if err := r.admitToolStart(e); err != nil {
		return nil, err
	}
	invocation := e.invocation()
	item, err := r.reuseOrCreateToolItem(e.CallID, invocation)
	if err != nil {
		return nil, err
	}
	ref := &openTool{
		callID: e.CallID, sourceCallID: e.SourceCallID, effect: e.Effect,
		modelCallSequence: e.ModelCallSequence, toolCallIndex: e.ToolCallIndex,
		item: item, attemptInvocation: invocation,
	}
	r.toolCallIDs[e.CallID] = struct{}{}
	r.toolPositions[toolPosition{modelCallSequence: e.ModelCallSequence, toolCallIndex: e.ToolCallIndex}] = e.CallID
	r.tools[e.CallID] = ref
	return ref, nil
}

func (r *reducer) openToolItemID(callID string) (identity.ItemID, bool) {
	ref, open := r.tools[callID]
	if !open {
		return identity.ItemID{}, false
	}
	return ref.item.ID(), true
}

func (r *reducer) completeTool(out *reduction, ref *openTool, e ToolPresentation, finishedAt time.Time) error {
	invocation := ref.attemptInvocation
	invocation.Result = e.Result
	var settlement transcript.Replacement
	var err error
	if e.Failure != nil {
		if validateErr := e.Failure.Validate(); validateErr != nil {
			return fmt.Errorf("tool %q failure: %w", invocation.Name, validateErr)
		}
		settlement, err = ref.item.FailToolCall(invocation, e.Offload, *e.Failure, ref.attemptStartedAt, finishedAt)
	} else {
		settlement, err = ref.item.CompleteToolCall(invocation, e.Offload, ref.attemptStartedAt, finishedAt)
	}
	if err != nil {
		return err
	}
	r.settleItem(out, settlement, e.MutatedPaths)
	return nil
}

func (r *reducer) compaction(summarized conversation.Compaction) (reduction, error) {
	item, err := transcript.NewCompaction(r.itemIdentity(NewItemID()), summarized)
	if err != nil {
		return reduction{}, fmt.Errorf("%w: compaction: %w", errReducerInvariant, err)
	}
	out := r.durable()
	out.completeItem(ItemWrite{item: item})
	return out, nil
}

// One commit holds the summary and the end of its Run. The next Run of the
// Session must not start between them.
func (r *reducer) endCompaction(completed CompactionCompleted) (reduction, error) {
	if r.cfg.Opened.Compaction() == nil {
		return reduction{}, fmt.Errorf("%w: compaction ends a run with another purpose", errExecutorContract)
	}
	out, err := r.compaction(completed.Compaction)
	if err != nil {
		return reduction{}, err
	}
	terminal, err := r.finishedRun(run.Completed{})
	if err != nil {
		return reduction{}, fmt.Errorf("%w: compaction end: %w", errExecutorContract, err)
	}
	out.commit.Run = &terminal
	return out, nil
}
