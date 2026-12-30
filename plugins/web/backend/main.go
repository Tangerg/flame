package main

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/scope/tools/httpreq"
)

func configuredKey(name string) (apiKey, error) {
	value, present := os.LookupEnv(name)
	if !present {
		return newAPIKey(nil)
	}
	return newAPIKey(&value)
}

func declare(data string) (backend.Unit, error) {
	jina, err := configuredKey("JINA_API_KEY")
	if err != nil {
		return backend.Unit{}, err
	}
	tavily, err := configuredKey("TAVILY_API_KEY")
	if err != nil {
		return backend.Unit{}, err
	}
	var allowedHosts []string
	if raw, present := os.LookupEnv("HTTP_ALLOWED_HOSTS"); present {
		if err := json.Unmarshal([]byte(raw), &allowedHosts); err != nil {
			return backend.Unit{}, fmt.Errorf("web: HTTP_ALLOWED_HOSTS must be a JSON array of hosts: %w", err)
		}
		if allowedHosts == nil {
			return backend.Unit{}, errors.New("web: HTTP_ALLOWED_HOSTS must be a JSON array of hosts")
		}
	}
	requests, err := newRequests(httpreq.ClientConfig{AllowedHosts: allowedHosts})
	if err != nil {
		return backend.Unit{}, err
	}
	return newUnit(data, providerKeys{jina: jina, tavily: tavily}, requests)
}

func main() { backend.Main(declare) }
