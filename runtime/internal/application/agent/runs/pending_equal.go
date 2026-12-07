package runs

import "slices"

func (p Pending) Equal(other Pending) bool {
	return p.ExecutorID == other.ExecutorID &&
		p.CreatedAt.Equal(other.CreatedAt) &&
		slices.EqualFunc(p.Interrupts, other.Interrupts, OpenInterrupt.Equal) &&
		slices.EqualFunc(p.Continuations, other.Continuations, Continuation.Equal)
}

func (c Continuation) Equal(other Continuation) bool {
	return c.RunID == other.RunID && c.MemberID == other.MemberID && slices.Equal(c.DrainedTools, other.DrainedTools)
}

func (i OpenInterrupt) Equal(other OpenInterrupt) bool {
	if i.ItemID != other.ItemID || i.MemberID != other.MemberID || i.RequestID != other.RequestID || (i.Approval == nil) != (other.Approval == nil) {
		return false
	}
	return i.Approval == nil || *i.Approval == *other.Approval
}
