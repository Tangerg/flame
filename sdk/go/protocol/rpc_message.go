package protocol

import (
	"encoding/json/jsontext"
	"errors"

	"github.com/Tangerg/go-sdk/jsonrpc"
)

func DecodeRPCMessage(encoded []byte) (jsonrpc.Message, error) {
	// The Runtime also rejects duplicate names and invalid Unicode inside
	// opaque parameters, error data and results.
	if !jsontext.Value(encoded).IsValid() {
		return nil, errors.New("invalid JSON-RPC document")
	}
	message, err := jsonrpc.DecodeMessage(encoded)
	if err != nil {
		return nil, err
	}
	var id jsonrpc.ID
	switch msg := message.(type) {
	case *jsonrpc.Request:
		if msg.Method == "" {
			return nil, errors.New("JSON-RPC request method is empty")
		}
		if !msg.IsCall() {
			return msg, nil
		}
		id = msg.ID
	case *jsonrpc.Response:
		id = msg.ID
	}
	if value, ok := id.Raw().(string); !ok || value == "" {
		return nil, errors.New("JSON-RPC calls and responses require a string id")
	}
	return message, nil
}
