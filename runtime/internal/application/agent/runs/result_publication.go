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
}

func (t ToolResultCommitted) clone() ToolResultCommitted {
	t.Presentation = t.Presentation.clone()
	t.Publication = t.Publication.clone()
	return t
}
