package runs

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

type interruptProjection struct {
	events        []reduction
	items         []transcript.Item
	approvalItems map[int]transcript.Item
}

func (r *reducer) interrupt(requests []Interrupt, duration time.Duration) (factReduction, error) {
	if len(requests) == 0 {
		return factReduction{}, errors.New("runs: executor emitted an empty interrupt")
	}
	for _, request := range requests {
		if err := request.Validate(); err != nil {
			return factReduction{}, err
		}
	}
	projection, err := r.beginPark()
	if err != nil {
		return factReduction{}, err
	}
	projection.approvalItems = make(map[int]transcript.Item)
	open := r.tools.drain()
	matched := matchToolApprovals(open, requests)
	priorDrained := r.resume.remainingDrainedTools()
	r.drained = mergeDrainedTools(priorDrained, drainedToolRefs(open, matched))
	if err := r.projectInterruptedTools(&projection, open, matched); err != nil {
		return factReduction{}, err
	}
	pending, err := r.projectPendingInterrupts(&projection, requests)
	if err != nil {
		return factReduction{}, err
	}

	return r.finishPark(projection, open, pending, duration)
}

func (r *reducer) projectInterruptedTools(
	projection *interruptProjection,
	open []*openTool,
	matched map[*openTool]matchedApproval,
) error {
	for _, ref := range open {
		if match, ok := matched[ref]; ok {
			if err := r.projectToolApproval(projection, ref, match.index, match.prompt); err != nil {
				return err
			}
			continue
		}
		r.endToolAttempt(ref)
		projection.items = append(projection.items, ref.item)
	}
	return nil
}

func (r *reducer) projectToolApproval(
	projection *interruptProjection,
	ref *openTool,
	interruptIndex int,
	prompt ApprovalPrompt,
) error {
	r.endToolAttempt(ref)
	item, publishStart, err := r.approvalItem(prompt, ref)
	if err != nil {
		return err
	}
	projection.approvalItems[interruptIndex] = item
	return projection.appendToolItem(item, publishStart)
}

func (r *reducer) projectPendingInterrupts(
	projection *interruptProjection,
	interrupts []Interrupt,
) ([]transcript.Interrupt, error) {
	pending := make([]transcript.Interrupt, 0, len(interrupts))
	for index, value := range interrupts {
		projected, err := r.projectPendingInterrupt(projection, index, value)
		if err != nil {
			return nil, err
		}
		pending = append(pending, projected)
	}
	return pending, nil
}

func (r *reducer) projectPendingInterrupt(
	projection *interruptProjection,
	index int,
	pending Interrupt,
) (transcript.Interrupt, error) {
	switch pending := pending.(type) {
	case ApprovalPrompt:
		if item, ok := projection.approvalItems[index]; ok {
			return approvalTranscriptInterrupt(item, pending), nil
		}
		item, projected, publishStart, err := r.approvalInterrupt(pending)
		if err != nil {
			return transcript.Interrupt{}, err
		}
		if err := projection.appendToolItem(item, publishStart); err != nil {
			return transcript.Interrupt{}, err
		}
		return projected, nil
	case QuestionPrompt:
		item, projected, err := r.questionInterrupt(pending)
		if err != nil {
			return transcript.Interrupt{}, err
		}
		projection.events = append(projection.events, projection.completeItem(item))
		return projected, nil
	default:
		return transcript.Interrupt{}, fmt.Errorf("interrupt %T is invalid", pending)
	}
}

func (p *interruptProjection) appendToolItem(item transcript.Item, publishStart bool) error {
	p.items = append(p.items, item)
	if !publishStart {
		return nil
	}
	started, err := newToolItemStart(item)
	if err != nil {
		return err
	}
	p.events = append(p.events, reduction{Event: ItemStarted{Item: started}})
	return nil
}

func (r *reducer) suspend(duration time.Duration) (factReduction, error) {
	projection, err := r.beginPark()
	if err != nil {
		return factReduction{}, err
	}
	open := r.tools.drain()
	r.drained = mergeDrainedTools(
		r.resume.remainingDrainedTools(),
		drainedToolRefs(open, nil),
	)
	for _, ref := range open {
		r.endToolAttempt(ref)
		projection.items = append(projection.items, ref.item)
	}
	return r.finishPark(projection, open, nil, duration)
}

func (p *interruptProjection) completeItem(item transcript.Item) reduction {
	p.items = append(p.items, item)
	return reduction{Event: ItemCompleted{Item: item}}
}

func (r *reducer) beginPark() (interruptProjection, error) {
	var projection interruptProjection
	events, err := r.retainIncompleteModelOutput(ModelObservation{}, projection.completeItem)
	projection.events = events
	return projection, err
}

func (r *reducer) finishPark(projection interruptProjection, open []*openTool, pending []transcript.Interrupt, duration time.Duration) (factReduction, error) {
	r.segmentDuration = duration
	waiting, err := r.parkedRun()
	if err != nil {
		return factReduction{}, err
	}
	// A park commits the waiting Run and every Item in one transaction before
	// publishing any of these events.
	commit := r.newEventCommit()
	commit.State = StateSuspend
	commit.Run = &waiting
	commit.Items = newItemWrites(projection.items...)
	return factReduction{
		events:          append(projection.events, reduction{Event: SegmentFinished{Run: waiting, Interrupts: pending}}),
		parkCommit:      commit,
		toolInvocations: closedToolInvocationCommits(r.cfg.Opened.ActiveSegmentID(), open),
	}, nil
}

func (r *reducer) approvalInterrupt(prompt ApprovalPrompt) (transcript.Item, transcript.Interrupt, bool, error) {
	item, publishStart, err := r.approvalItem(prompt, nil)
	if err != nil {
		return transcript.Item{}, transcript.Interrupt{}, false, err
	}
	return item, approvalTranscriptInterrupt(item, prompt), publishStart, nil
}

func (r *reducer) approvalItem(prompt ApprovalPrompt, ref *openTool) (transcript.Item, bool, error) {
	arguments, err := tool.ParseArguments(prompt.Arguments)
	if err != nil {
		return transcript.Item{}, false, fmt.Errorf("approval tool %q arguments: %w", prompt.Tool.PublishedName(prompt.QualifiedName), err)
	}
	if ref != nil {
		call, _ := ref.item.ToolCall()
		if !call.Invocation.MatchesSource(prompt.Tool.PublishedName(prompt.QualifiedName), prompt.Tool, prompt.SourceFingerprint) {
			return transcript.Item{}, false, errors.New("approval prompt changes Tool identity")
		}
		return ref.item, false, nil
	}
	item, reused, err := r.reuseOrCreateToolItem(
		prompt.CallID, transcript.ToolInvocation{Source: prompt.Tool, SourceFingerprint: prompt.SourceFingerprint, Name: prompt.Tool.PublishedName(prompt.QualifiedName), Title: prompt.Title, Input: transcript.AdmittedInput(arguments)}, prompt.SafetyClass,
	)
	if err != nil {
		return transcript.Item{}, false, err
	}
	r.removeDrained(item.ID())
	return item, !reused, nil
}

func approvalTranscriptInterrupt(item transcript.Item, prompt ApprovalPrompt) transcript.Interrupt {
	call, _ := item.ToolCall()
	return transcript.Interrupt{
		ItemID:         item.ID(),
		ItemOccurredAt: item.OccurredAt(),
		RunID:          item.RunID(),
		Prompt: transcript.Approval{
			Tool: call.Invocation, Cause: prompt.Cause,
		},
	}
}

type matchedApproval struct {
	index  int
	prompt ApprovalPrompt
}

func matchToolApprovals(open []*openTool, values []Interrupt) map[*openTool]matchedApproval {
	matched := make(map[*openTool]matchedApproval)
	for index, value := range values {
		approval, ok := value.(ApprovalPrompt)
		if !ok {
			continue
		}
		for _, ref := range open {
			if ref.callID != approval.CallID {
				continue
			}
			if _, used := matched[ref]; used {
				continue
			}
			matched[ref] = matchedApproval{index: index, prompt: approval}
			break
		}
	}
	return matched
}

func drainedToolRefs(
	open []*openTool,
	matched map[*openTool]matchedApproval,
) []DrainedTool {
	var drained []DrainedTool
	for _, ref := range open {
		_, activeApproval := matched[ref]
		if !activeApproval {
			drained = append(drained, DrainedTool{
				ItemID: ref.item.ID(), CallID: ref.callID, SourceCallID: ref.sourceCallID,
			})
		}
	}
	return drained
}

func mergeDrainedTools(groups ...[]DrainedTool) []DrainedTool {
	var merged []DrainedTool
	seen := make(map[identity.ItemID]struct{})
	for _, group := range groups {
		for _, tool := range group {
			if _, duplicate := seen[tool.ItemID]; duplicate {
				continue
			}
			seen[tool.ItemID] = struct{}{}
			merged = append(merged, tool)
		}
	}
	return merged
}

func (r *reducer) removeDrained(itemID identity.ItemID) {
	r.drained = slices.DeleteFunc(r.drained, func(tool DrainedTool) bool {
		return tool.ItemID == itemID
	})
}

func (r *reducer) incompleteStartedToolItem(ref *openTool) (reduction, error) {
	r.endToolAttempt(ref)
	settlement, err := ref.item.AbandonStartedToolCall(ref.attemptInvocation, nil, ref.attemptStartedAt, ref.finishedAt)
	if err != nil {
		return reduction{}, err
	}
	return r.settleItem(settlement, nil), nil
}

func (r *reducer) abandonUnstartedToolItem(ref *openTool) (reduction, error) {
	finishedAt := r.now()
	if finishedAt.Before(ref.item.OccurredAt()) {
		return reduction{}, fmt.Errorf("tool call %q finish time precedes occurrence time", ref.callID)
	}
	settlement, err := ref.item.AbandonToolCall(nil, finishedAt)
	if err != nil {
		return reduction{}, err
	}
	return r.settleItem(settlement, nil), nil
}

func (r *reducer) endToolAttempt(ref *openTool) {
	ref.finishedAt = r.now()
}

func (r *reducer) questionInterrupt(prompt QuestionPrompt) (transcript.Item, transcript.Interrupt, error) {
	question := prompt.question()
	id, err := r.nextItemID()
	if err != nil {
		return transcript.Item{}, transcript.Interrupt{}, err
	}
	item, err := transcript.NewQuestion(r.itemIdentity(id, r.now()), question)
	if err != nil {
		return transcript.Item{}, transcript.Interrupt{}, err
	}
	return item, transcript.Interrupt{
		ItemID: id, ItemOccurredAt: item.OccurredAt(),
		RunID: r.cfg.Opened.ID(), Prompt: question,
	}, nil
}

type openTools struct {
	byCallID map[string]*openTool
	direct   []*openTool
}

func newOpenTools() openTools {
	return openTools{byCallID: make(map[string]*openTool)}
}

func (o *openTools) add(tool *openTool) {
	if o.byCallID == nil {
		o.byCallID = make(map[string]*openTool)
	}
	o.byCallID[tool.callID] = tool
	if tool.modelCallSequence == 0 {
		o.direct = append(o.direct, tool)
	}
}

func (o *openTools) get(callID string) (*openTool, bool) {
	tool, ok := o.byCallID[callID]
	return tool, ok
}

func (o *openTools) remove(callID string) {
	tool, present := o.byCallID[callID]
	if !present {
		return
	}
	delete(o.byCallID, callID)
	if tool.modelCallSequence > 0 {
		return
	}
	for index, direct := range o.direct {
		if direct != tool {
			continue
		}
		copy(o.direct[index:], o.direct[index+1:])
		o.direct[len(o.direct)-1] = nil
		o.direct = o.direct[:len(o.direct)-1]
		return
	}
}

func (o *openTools) drain() []*openTool {
	ordered := o.ordered()
	clear(o.byCallID)
	clear(o.direct)
	o.direct = nil
	return ordered
}

func (o *openTools) ordered() []*openTool {
	attributed := make([]*openTool, 0, len(o.byCallID)-len(o.direct))
	for _, tool := range o.byCallID {
		if tool.modelCallSequence > 0 {
			attributed = append(attributed, tool)
		}
	}
	slices.SortFunc(attributed, func(a, b *openTool) int {
		if byModelCall := cmp.Compare(a.modelCallSequence, b.modelCallSequence); byModelCall != 0 {
			return byModelCall
		}
		return cmp.Compare(a.toolCallIndex, b.toolCallIndex)
	})
	return append(slices.Clone(o.direct), attributed...)
}

func (o *openTools) clone() openTools {
	cloned := newOpenTools()
	for _, current := range o.ordered() {
		cloned.add(cloneOpenTool(current))
	}
	return cloned
}

func cloneOpenTool(current *openTool) *openTool {
	if current == nil {
		return nil
	}
	return new(*current)
}

func (r *reducer) drainTools() ([]reduction, error) {
	out, err := r.abandonUnconsumedResumeTools()
	if err != nil {
		return nil, err
	}
	tools := r.tools.drain()
	for _, ref := range tools {
		incomplete, err := r.incompleteStartedToolItem(ref)
		if err != nil {
			return nil, err
		}
		out = append(out, incomplete)
	}
	return out, nil
}
