package delivery

import (
	"cmp"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func runCommandFingerprint(name Name, parameters any, capabilities *protocol.ClientCapabilities) (string, error) {
	if request, ok := parameters.(protocol.RespondRunRequest); ok {
		request.Answers = slices.Clone(request.Answers)
		slices.SortFunc(request.Answers, func(a, b protocol.Answer) int { return cmp.Compare(a.RequestID, b.RequestID) })
		parameters = request
	}
	identity := struct {
		Request        any                      `json:"request"`
		InterruptTypes []protocol.InterruptType `json:"interruptTypes,omitempty"`
		ChildRuns      bool                     `json:"childRuns"`
	}{Request: parameters}
	if capabilities != nil {
		identity.InterruptTypes = slices.Clone(capabilities.InterruptTypes)
		slices.Sort(identity.InterruptTypes)
		identity.ChildRuns = capabilities.Features[protocol.FeatureChildRuns].Enabled
	}
	return operationFingerprint(name, identity)
}
