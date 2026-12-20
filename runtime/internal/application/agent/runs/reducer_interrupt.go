package runs

import (
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

// All members, including those without a local request, suspend in the same
// transaction. Their events are published only after the tree commit succeeds.
type parkedMember struct {
	reduction
	interrupts []OpenInterrupt
	drained    []DrainedTool
}

func (r *reducer) park(requests []MemberInterruption, duration time.Duration) (parkedMember, error) {
	p := parkedMember{reduction: r.durable()}
	if err := r.retainIncompleteModelOutput(&p.reduction, ModelObservation{}); err != nil {
		return parkedMember{}, err
	}
	// Approval precedes dispatch. Every already started attempt, including
	// a tool asking a question, is drained independently of the requests.
	started := r.takeTools()
	for _, ref := range started {
		p.commit.Items = append(p.commit.Items, ItemWrite{item: ref.item})
		p.commit.ToolInvocations = append(p.commit.ToolInvocations, ToolInvocationCommit{
			ToolAttempt: ref.attempt(p.commit.SegmentID, ToolInvocationIncomplete, r.now()),
		})
	}

	var prompts []transcript.Interrupt
	for _, request := range requests {
		prompt, err := r.parkInterrupt(&p, request)
		if err != nil {
			return parkedMember{}, err
		}
		prompts = append(prompts, prompt)
	}
	p.drained = r.resume.remainingDrainedTools()
	for _, ref := range started {
		p.drained = append(p.drained, DrainedTool{
			ItemID: ref.item.ID(), CallID: ref.callID, SourceCallID: ref.sourceCallID,
		})
	}

	r.segmentDuration = duration
	waiting, err := r.parkedRun()
	if err != nil {
		return parkedMember{}, err
	}
	r.finishSegment(&p.reduction, SegmentFinished{Run: waiting, Interrupts: prompts})
	return p, p.validate(run.Waiting)
}

func (r *reducer) parkInterrupt(p *parkedMember, request MemberInterruption) (transcript.Interrupt, error) {
	open := OpenInterrupt{MemberID: request.MemberID, RequestID: request.RequestID}
	var item transcript.Item
	switch prompt := request.Interrupt.(type) {
	case ApprovalPrompt:
		name, arguments := prompt.ToolCall()
		invocation := transcript.ToolInvocation{
			Name: name, Title: prompt.Title, Source: prompt.Tool, SourceFingerprint: prompt.SourceFingerprint, Input: transcript.AdmittedInput(arguments),
		}
		var reused bool
		var err error
		item, reused, err = r.reuseOrCreateToolItem(prompt.CallID, invocation, prompt.Tool.SafetyClass())
		if err != nil {
			return transcript.Interrupt{}, err
		}
		open.Approval = new(prompt.Review())
		p.commit.Items = append(p.commit.Items, ItemWrite{item: item})
		if !reused {
			started, err := newToolItemStart(item)
			if err != nil {
				return transcript.Interrupt{}, err
			}
			p.events = append(p.events, ItemStarted{Item: started})
		}
	case QuestionPrompt:
		id, err := r.nextItemID()
		if err != nil {
			return transcript.Interrupt{}, err
		}
		item, err = transcript.NewQuestion(r.itemIdentity(id, r.now()), prompt.question())
		if err != nil {
			return transcript.Interrupt{}, err
		}
		p.completeItem(ItemWrite{item: item})
	default:
		return transcript.Interrupt{}, fmt.Errorf("interrupt %T is invalid", request.Interrupt)
	}
	open.ItemID = item.ID()
	p.interrupts = append(p.interrupts, open)
	return open.project(item)
}
