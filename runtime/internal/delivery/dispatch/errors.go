package dispatch

import (
	json "encoding/json/v2"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
)

func Error(requestID string, err error) *jsonrpc.Error {
	failure := protocol.ProjectError(err)
	data := failure.Problem()
	// The current request ID belongs to the exchange, never to a stored refusal.
	if !failure.Recorded() {
		data.RequestID = requestID
	}
	code, ok := protocol.ProblemCode(data.Code)
	if !ok || protocol.ValidateWireTree(data) != nil {
		return invalidProblemResponse()
	}
	encoded, err := json.Marshal(data, json.Deterministic(true))
	if err != nil {
		return invalidProblemResponse()
	}
	return protocol.NewRPCError(code, data.Message, encoded)
}

func invalidProblemResponse() *jsonrpc.Error {
	data := protocol.ProjectError(protocol.ErrInternal).Problem()
	encoded, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	return protocol.NewRPCError(protocol.RPCInternalError, data.Message, encoded)
}
