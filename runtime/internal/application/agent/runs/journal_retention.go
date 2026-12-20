package runs

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

const (
	retainedEventHeaderBytes    = 128
	retainedRunHeaderBytes      = 256
	retainedItemHeaderBytes     = 192
	retainedSliceEntryBytes     = 64
	retainedMapEntryBytes       = 96
	retainedQuestionFieldBytes  = 96
	retainedQuestionOptionBytes = 64
	retainedInterruptBytes      = 128
	retainedEffectHeaderBytes   = 128
	retainedPlanEntryBytes      = 64
)

func retainedBytes(event Event) int {
	return retainedEventHeaderBytes + len(event.RunID.String()) + len(event.SegmentID.String()) +
		event.Payload.retainedBytes()
}

func retainedRunBytes(value run.Run) int {
	lineage, selection := value.Lineage(), value.ModelSelection()
	bytes := retainedRunHeaderBytes + stringsBytes(
		value.SessionID().String(),
		value.ID().String(),
		lineage.SpawnedByItemID().String(),
		lineage.ParentRunID().String(),
		lineage.RootRunID().String(),
		value.GoalIncarnationID().String(),
		value.ActiveSegmentID().String(),
		selection.Provider(),
		selection.Model(),
		selection.ReasoningEffort(),
	)
	ending, _ := value.Ending()
	switch ending := ending.(type) {
	case run.Canceled:
		bytes += len(ending.Detail)
	case run.TimedOut:
		bytes += len(ending.Detail)
	case run.Failed:
		bytes += len(ending.Failure.Detail) + len(ending.Failure.DocURL)
	case run.Lost:
		bytes += len(ending.Loss.Detail)
	}
	effects := value.UnresolvedEffects()
	bytes += cap(effects) * retainedEffectHeaderBytes
	for _, effect := range effects {
		bytes += stringsBytes(effect.ProcessID(), effect.EffectID(), effect.Reason(), effect.Detail(), effect.Output())
	}
	usage, _ := value.Metrics().Usage()
	bytes += retainedUsageBytes(usage)
	bytes += cap(value.Capabilities().InterruptTypes) * retainedSliceEntryBytes
	return bytes
}

func retainedItemBytes(item transcript.Item) int {
	bytes := retainedItemHeaderBytes + stringsBytes(item.SessionID().String(), item.ID().String(), item.RunID().String())
	switch payload := item.Body().(type) {
	case transcript.UserMessageBody:
		bytes += retainedContentBytes(payload.Content)
	case transcript.AgentMessageBody:
		bytes += retainedContentBytes(payload.Content)
	case transcript.ReasoningBody:
		bytes += len(payload.Text)
	case transcript.QuestionBody:
		bytes += retainedQuestionBytes(payload.Question)
	case transcript.CompactionBody:
		bytes += len(payload.Summary)
	case transcript.ToolCallBody:
		bytes += len(payload.SafetyClass)
		if decision := payload.Approval; decision != nil {
			bytes += stringsBytes(string(decision.Decision()), decision.Reason(), string(decision.RememberScope()))
			if edit := decision.EditedArguments(); edit != nil {
				bytes += len(edit.Canonical())
			}
		}
		bytes += retainedToolInvocationBytes(payload.Invocation)
		bytes += retainedToolFailureBytes(payload.Failure)
	}
	return bytes
}

func retainedContentBytes(content []transcript.ContentBlock) int {
	bytes := cap(content) * retainedSliceEntryBytes
	for _, block := range content {
		bytes += len(block.Text) + len(block.MediaType) + cap(block.Bytes) + len(block.Label)
		bytes += cap(block.Citations) * retainedSliceEntryBytes
		for _, citation := range block.Citations {
			bytes += stringsBytes(string(citation.Source.Kind), citation.Source.Value, citation.Title, citation.Quote)
		}
	}
	return bytes
}

func retainedItemStartBytes(item ItemStart) int {
	if item.toolCall != nil {
		return retainedItemBytes(*item.toolCall)
	}
	identity := item.Identity()
	return retainedItemHeaderBytes + stringsBytes(identity.SessionID.String(), identity.RunID.String(), identity.ItemID.String())
}

func retainedPlanSnapshotBytes(snapshot PlanSnapshot) int {
	steps := snapshot.State.Steps()
	bytes := retainedEventHeaderBytes + len(snapshot.SessionID.String()) + cap(steps)*retainedPlanEntryBytes
	for _, item := range steps {
		bytes += len(item.ID) + len(item.Description)
	}
	return bytes
}

func retainedInterruptPayloadBytes(interrupt transcript.Interrupt) int {
	bytes := len(interrupt.ItemID.String()) + len(interrupt.RunID.String())
	switch prompt := interrupt.Prompt.(type) {
	case transcript.Approval:
		bytes += retainedToolInvocationBytes(prompt.Tool)
		bytes += len(prompt.Cause)
	case transcript.Question:
		bytes += retainedQuestionBytes(prompt)
	}
	return bytes
}

func retainedQuestionBytes(question transcript.Question) int {
	bytes := cap(question.Fields) * retainedQuestionFieldBytes
	for _, field := range question.Fields {
		bytes += stringsBytes(field.Prompt, field.Header)
		bytes += cap(field.Options) * retainedQuestionOptionBytes
		for _, option := range field.Options {
			bytes += stringsBytes(option.Label, option.Description, option.Preview)
		}
	}
	bytes += cap(question.Answers) * retainedSliceEntryBytes
	for _, values := range question.Answers {
		bytes += cap(values)*retainedSliceEntryBytes + stringsBytes(values...)
	}
	return bytes
}

func retainedToolInvocationBytes(invocation transcript.ToolInvocation) int {
	rejected, _ := invocation.Input.Rejected()
	bytes := len(invocation.Name) + len(invocation.Input.Arguments().Canonical()) + len(rejected)
	if server, remote, ok := invocation.Source.MCP(); ok {
		bytes += len(server.Name().String()) + len(remote.String())
		if installation, installed := server.Origin().Installation(); installed {
			bytes += len(installation.String())
		}
	}
	if invocation.Result != nil {
		bytes += len(invocation.Result.Canonical())
	}
	if invocation.Offload != nil {
		bytes += len(invocation.Offload.ID.String())
	}
	return bytes
}

func retainedToolFailureBytes(failure *tool.Failure) int {
	if failure == nil {
		return 0
	}
	return len(failure.Detail) + len(failure.DocURL)
}

func retainedUsageBytes(usage accounting.Usage) int {
	byModel := usage.ByModel()
	bytes := len(byModel) * retainedMapEntryBytes
	for model := range byModel {
		bytes += len(model)
	}
	return bytes
}

func stringsBytes(values ...string) int {
	var total int
	for _, value := range values {
		total += len(value)
	}
	return total
}
