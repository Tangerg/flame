package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

func (s configShape) configureModels(settings *Settings) error {
	providerID, modelID := s.Provider, s.Model
	if selected := os.Getenv("FLAME_PROVIDER"); selected != "" && selected != providerID {
		providerID, modelID = selected, ""
	}
	if selected := os.Getenv("FLAME_MODEL"); selected != "" {
		modelID = selected
	}
	if providerID == "" || modelID == "" {
		return errors.New("config: set provider and model in config.yaml or supply both FLAME_PROVIDER and FLAME_MODEL")
	}
	selection, err := flamemodel.New(providerID, modelID)
	if err != nil {
		return fmt.Errorf("config: default model: %w", err)
	}
	settings.DefaultSelection = selection

	fileConnection := s.APIKey != "" || s.BaseURL != ""
	if (fileConnection || s.UtilityModel != "") && s.Provider == "" {
		return errors.New("config: apiKey, baseUrl, and utilityModel require a provider in config.yaml")
	}
	if fileConnection {
		entry, err := fileProvider(s.Provider, s.APIKey, s.BaseURL)
		if err != nil {
			return fmt.Errorf("config: file provider: %w", err)
		}
		settings.ProviderSeeds = append(settings.ProviderSeeds, entry)
	}
	if s.UtilityModel != "" && s.UtilityModel != s.Model {
		role, err := modelref.NewRole(s.Provider, s.UtilityModel)
		if err != nil {
			return fmt.Errorf("config: utility model: %w", err)
		}
		settings.UtilityRole = role
	}

	var endpoint provider.BaseURL
	if value := os.Getenv("FLAME_BASEURL"); value != "" {
		endpoint, err = provider.NewBaseURL(value)
		if err != nil {
			return fmt.Errorf("config: FLAME_BASEURL: %w", err)
		}
		if !fileConnection || providerID != s.Provider {
			entry, err := provider.NewConfigured(providerID, provider.APIKey{}, endpoint)
			if err != nil {
				return err
			}
			settings.ProviderSeeds = append(settings.ProviderSeeds, entry)
		}
	}
	if value := os.Getenv("FLAME_APIKEY"); value != "" {
		key, err := provider.NewAPIKey(value)
		if err != nil {
			return fmt.Errorf("config: FLAME_APIKEY: %w", err)
		}
		settings.EnvironmentCredential, err = provider.NewEnvironmentCredential(providerID, key, endpoint)
		if err != nil {
			return err
		}
	}
	return nil
}

func fileProvider(id, key, endpoint string) (provider.Provider, error) {
	var (
		apiKey  provider.APIKey
		baseURL provider.BaseURL
		err     error
	)
	if key != "" {
		apiKey, err = provider.NewAPIKey(key)
		if err != nil {
			return provider.Provider{}, err
		}
	}
	if endpoint != "" {
		baseURL, err = provider.NewBaseURL(endpoint)
		if err != nil {
			return provider.Provider{}, err
		}
	}
	return provider.NewConfigured(id, apiKey, baseURL)
}
