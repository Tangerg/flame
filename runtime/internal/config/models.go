package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

func (s configShape) configureModels(settings *Settings, path string) error {
	providerID, modelID := s.Provider, s.Model
	if selected := os.Getenv("FLAME_PROVIDER"); selected != "" && selected != providerID {
		providerID, modelID = selected, ""
	}
	if selected := os.Getenv("FLAME_MODEL"); selected != "" {
		modelID = selected
	}
	if providerID == "" || modelID == "" {
		return fmt.Errorf("config: no default model, set provider and model in %s or both FLAME_PROVIDER and FLAME_MODEL", path)
	}
	selection, err := flamemodel.New(providerID, modelID)
	if err != nil {
		return fmt.Errorf("config: default model: %w", err)
	}
	settings.DefaultSelection = selection

	if s.Provider == "" && (s.APIKey != "" || s.BaseURL != "" || s.UtilityModel != "") {
		return errors.New("config: apiKey, baseUrl, and utilityModel require a provider in config.yaml")
	}
	if s.UtilityModel != "" {
		settings.UtilityModel, err = flamemodel.New(s.Provider, s.UtilityModel)
		if err != nil {
			return fmt.Errorf("config: utility model: %w", err)
		}
	}
	settings.Connections = map[string]provider.Connection{}
	for _, source := range []struct{ name, provider, baseURL, key string }{
		{path, s.Provider, s.BaseURL, s.APIKey},
		{"FLAME_BASEURL and FLAME_APIKEY", providerID, os.Getenv("FLAME_BASEURL"), os.Getenv("FLAME_APIKEY")},
	} {
		connection, err := overridden(settings.Connections[source.provider], source.baseURL, source.key)
		if err != nil {
			return fmt.Errorf("config: %s: %w", source.name, err)
		}
		if connection.Present() {
			settings.Connections[source.provider] = connection
		}
	}
	return nil
}

// overridden replaces the parts that are set. A key stays with the address it
// was set for.
func overridden(connection provider.Connection, baseURL, key string) (provider.Connection, error) {
	if baseURL != "" {
		address, err := provider.NewBaseURL(baseURL)
		if err != nil {
			return provider.Connection{}, err
		}
		connection = connection.At(address)
	}
	if key != "" {
		secret, err := provider.NewAPIKey(key)
		if err != nil {
			return provider.Connection{}, err
		}
		connection = connection.WithKey(secret)
	}
	return connection, nil
}
