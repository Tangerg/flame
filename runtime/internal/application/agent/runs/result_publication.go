package runs

import (
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

type ResultReceipt struct {
	CallID string
	Digest scoperun.Digest
}

type ResultPublication struct {
	Digest      scoperun.Digest
	ModelResult chat.ToolResult
}

func (p ResultPublication) clone() ResultPublication {
	p.ModelResult = p.ModelResult.Clone()
	return p
}

type ToolResultCommitted struct {
	executionFactBase
	Start        ToolCallStarted
	Presentation ToolPresentation
	Publication  ResultPublication
	// Only the last new result of a complete round carries its ordered model feedback.
	RoundResults []chat.ToolResult
}

func (t ToolResultCommitted) clone() ToolResultCommitted {
	t.Presentation = t.Presentation.clone()
	t.Publication = t.Publication.clone()
	round := make([]chat.ToolResult, len(t.RoundResults))
	for index, result := range t.RoundResults {
		round[index] = result.Clone()
	}
	t.RoundResults = round
	return t
}
