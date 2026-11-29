package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"os"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
)

type releaseEvidenceFault struct {
	commandID    pluginmcp.CommandID
	withheldRead bool
}

func (p *probe) interruptProviderRelease(original jsontext.Value, line []byte) ([]byte, error) {
	var incoming request
	if err := json.Unmarshal(original, &incoming); err != nil {
		return nil, err
	}
	var reply struct {
		Result jsontext.Value `json:"result"`
	}
	if err := json.Unmarshal(line, &reply); err != nil {
		return nil, err
	}
	switch incoming.semantic() {
	case p.method:
		if _, err := pluginmcp.DecodeReply[struct{}](reply.Result); err != nil {
			return nil, err
		}
		commandID := incoming.Params.CommandID
		if err := commandID.Validate(); err != nil {
			return nil, err
		}
		if p.providerRelease.commandID != "" {
			return line, os.WriteFile(p.evidence+".recovered", []byte(commandID), 0600)
		}
		p.providerRelease.commandID = commandID
		if err := os.WriteFile(p.evidence+".close", []byte(commandID), 0600); err != nil {
			return nil, err
		}
	case pluginmcp.ReceiptMethod:
		var lookup pluginmcp.ReceiptRequest
		if err := json.Unmarshal(incoming.Params.Input, &lookup); err != nil {
			return nil, err
		}
		if lookup.Method != p.method {
			return line, nil
		}
		receipt, err := pluginmcp.DecodeReply[pluginmcp.Receipt](reply.Result)
		if err != nil || !receipt.Found {
			return nil, errors.Join(errors.New("provider release receipt was not committed"), err)
		}
		if p.providerRelease.withheldRead {
			return line, os.WriteFile(p.evidence+".recovered", []byte(lookup.ID), 0600)
		}
		p.providerRelease.withheldRead = true
		if err := os.WriteFile(p.evidence+".receipt", []byte(lookup.ID), 0600); err != nil {
			return nil, err
		}
	}
	return replaceReply(line, jsontext.Value(`{"unavailable":true}`))
}
