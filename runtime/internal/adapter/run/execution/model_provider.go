package execution

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const jsonNull = "null"

type modelProviderWire struct {
	Binding contributionBindingWire `json:"binding"`
	Profile modelprovider.Profile   `json:"profile"`
	Chat    modelprovider.Chat      `json:"chat"`
}

func encodeModelProvider(capture *modeladapter.ProviderCapture) (jsontext.Value, error) {
	if capture == nil {
		return jsontext.Value(jsonNull), nil
	}
	if err := capture.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(modelProviderWire{Binding: frozenContribution(capture.Binding), Profile: capture.Profile, Chat: capture.Chat})
}

func decodeModelProvider(value jsontext.Value) (*modeladapter.ProviderCapture, error) {
	if len(value) == 0 {
		return nil, errors.New("execution: frozen model provider is required")
	}
	if bytes.Equal(value, []byte(jsonNull)) {
		return nil, nil
	}
	var wire modelProviderWire
	if err := framevalue.DecodeValue(value, &wire, "execution: frozen model provider"); err != nil {
		return nil, err
	}
	contract, err := modelprovider.Contract()
	if err != nil {
		return nil, err
	}
	binding, err := wire.Binding.binding(contract.Identity())
	if err != nil {
		return nil, err
	}
	capture := &modeladapter.ProviderCapture{Binding: binding, Profile: wire.Profile, Chat: wire.Chat}
	return capture, capture.Validate()
}
