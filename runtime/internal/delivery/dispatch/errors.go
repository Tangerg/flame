package dispatch

import (
	json "encoding/json/v2"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
)

func errorToRPC(err error) *jsonrpc.Error {
	if err == nil {
		return nil
	}
	return marshalFailure(protocol.ProjectError(err))
}

func marshalFailure(failure protocol.Failure) *jsonrpc.Error {
	data := failure.RPCData()
	code, ok := protocol.ProblemCode(data.Problem.Type)
	if !ok || protocol.ValidateWireTree(data) != nil {
		return invalidProblemResponse("the runtime could not encode a valid error response")
	}
	encoded, err := json.Marshal(data, json.Deterministic(true))
	if err != nil {
		return invalidProblemResponse("the runtime could not serialize a valid error response")
	}
	return protocol.NewRPCError(code, data.Problem.Type, encoded)
}

func problemError(sentinel error, detail string) *jsonrpc.Error {
	return marshalFailure(protocol.NewFailure(sentinel, detail))
}

func invalidProblemResponse(detail string) *jsonrpc.Error {
	fallback := protocol.RPCFailureData{
		Problem: protocol.ProblemData{Type: protocol.ProblemInternalError, Detail: detail},
	}
	encoded, err := json.Marshal(fallback, json.Deterministic(true))
	if err != nil {
		return protocol.NewRPCError(protocol.RPCInternalError, protocol.ProblemInternalError, nil)
	}
	return protocol.NewRPCError(protocol.RPCInternalError, protocol.ProblemInternalError, encoded)
}
