package mcp

import sdk "github.com/Tangerg/go-sdk/mcp"

func NewProcessClient() (*sdk.Client, error) {
	client := sdk.NewClient(&sdk.Implementation{Name: "flame", Version: "1"}, &sdk.ClientOptions{Capabilities: &sdk.ClientCapabilities{}})
	if err := RegisterClient(client); err != nil {
		return nil, err
	}
	return client, nil
}
