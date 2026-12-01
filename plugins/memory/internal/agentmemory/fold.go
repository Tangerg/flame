package agentmemory

type FoldPlan struct {
	InsertContents []Content
	PruneIDs       []ItemID
}

func (p Publication) Fold(existing []Item) (FoldPlan, error) {
	additions := make(map[string]struct{}, len(p.contents))
	for _, content := range p.contents {
		additions[content] = struct{}{}
	}
	var plan FoldPlan
	available := MaxVisiblePerTarget
	for _, item := range existing {
		if err := validateGenerationItem(p.project, item); err != nil {
			return FoldPlan{}, err
		}
		if _, proposed := additions[item.content]; proposed {
			delete(additions, item.content)
		} else if p.canPrune(item) {
			plan.PruneIDs = append(plan.PruneIDs, item.id)
			continue
		}
		if item.status != StatusRejected {
			available--
		}
	}
	for _, content := range p.contents {
		if available <= 0 {
			break
		}
		if _, needed := additions[content]; needed {
			plan.InsertContents = append(plan.InsertContents, Content{text: content})
			available--
		}
	}
	return plan, nil
}

func (p Publication) canPrune(item Item) bool {
	revision, observed := p.basis[item.id]
	return observed && revision == item.Revision() && item.origin == OriginAuto && item.status == StatusPending && !item.pinned
}
