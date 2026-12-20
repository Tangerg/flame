package delivery

import (
	"cmp"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func runCommandFingerprint(name Name, parameters any) (string, error) {
	if request, ok := parameters.(protocol.RespondRunRequest); ok {
		request.Answers = slices.Clone(request.Answers)
		slices.SortFunc(request.Answers, func(a, b protocol.Answer) int { return cmp.Compare(a.RequestID, b.RequestID) })
		parameters = request
	}
	return operationFingerprint(name, parameters)
}
