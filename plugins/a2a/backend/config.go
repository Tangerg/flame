package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/plugins/a2a/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	scopea2a "github.com/Tangerg/scope/a2a"
	"github.com/Tangerg/scope/httpguard"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type agentSpec struct {
	Name              string   `json:"name"`
	CardURL           string   `json:"cardUrl"`
	AllowedRPCOrigins []string `json:"allowedRpcOrigins,omitempty"`
	Description       string   `json:"description,omitempty"`
}

type agent struct {
	info      wire.Agent
	endpoint  scopea2a.Endpoint
	authority framevalue.Digest
}

var agentName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

const (
	maxAgents                = 32
	maxAgentRPCOrigins       = 32
	maxAgentDescriptionBytes = 4096
)

func configureAgents(specs []agentSpec) (map[string]agent, error) {
	if len(specs) > maxAgents {
		return nil, fmt.Errorf("a2a: at most %d agents may be configured", maxAgents)
	}
	agents := make(map[string]agent, len(specs))
	for _, spec := range specs {
		if _, duplicate := agents[spec.Name]; duplicate {
			return nil, errors.New("a2a: duplicate agent name")
		}
		configured, err := newAgent(spec)
		if err != nil {
			return nil, err
		}
		agents[spec.Name] = configured
	}
	return agents, nil
}

func newAgent(spec agentSpec) (agent, error) {
	if !agentName.MatchString(spec.Name) || !utf8.ValidString(spec.Description) || len(spec.Description) > maxAgentDescriptionBytes {
		return agent{}, errors.New("a2a: invalid agent name or description")
	}
	if !boundedEndpoint(spec.CardURL) {
		return agent{}, errors.New("a2a: invalid card URL")
	}
	card, err := httpguard.ParseEndpoint(spec.CardURL)
	if err != nil {
		return agent{}, fmt.Errorf("a2a: invalid card URL: %w", err)
	}
	if card.HasFragment() {
		return agent{}, errors.New("a2a: card URL must not include a fragment")
	}
	if len(spec.AllowedRPCOrigins) > maxAgentRPCOrigins {
		return agent{}, fmt.Errorf("a2a: at most %d RPC origins may be configured per agent", maxAgentRPCOrigins)
	}
	origins := []string{card.Origin().String()}
	for _, raw := range spec.AllowedRPCOrigins {
		if !boundedEndpoint(raw) {
			return agent{}, errors.New("a2a: invalid RPC origin")
		}
		origin, err := httpguard.ParseOrigin(raw)
		if err != nil {
			return agent{}, fmt.Errorf("a2a: invalid RPC origin: %w", err)
		}
		origins = append(origins, origin.String())
	}
	slices.Sort(origins)
	origins = slices.Compact(origins)
	client := httpguard.FrameLimit{MaxBytes: maxResponseBytes, TooLarge: errResponseLimit}.Client()
	client.Timeout = rpcTimeout
	return agent{
		info:      wire.Agent{Name: spec.Name, Description: spec.Description},
		endpoint:  scopea2a.Endpoint{CardURL: card.String(), AllowedRPCOrigins: origins, HTTPClient: client, CardTimeout: discoveryTimeout},
		authority: identity.DigestStrings(append([]string{card.String()}, origins...)...),
	}, nil
}

const maxEndpointBytes = 8192

func boundedEndpoint(raw string) bool {
	return len(raw) > 0 && len(raw) <= maxEndpointBytes && strings.TrimSpace(raw) == raw
}
