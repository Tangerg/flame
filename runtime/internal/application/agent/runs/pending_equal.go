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

func (o OpenInterrupt) Equal(other OpenInterrupt) bool {
	if o.ItemID != other.ItemID || o.MemberID != other.MemberID || o.RequestID != other.RequestID || (o.Approval == nil) != (other.Approval == nil) {
		return false
	}
	return o.Approval == nil || *o.Approval == *other.Approval
}
