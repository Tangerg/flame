package protocol

import (
	"maps"
	"slices"
)

// There is deliberately no list of renderable event types: a client that cannot
// follow the authoritative stream cannot be served a shortened one.
type ClientCapabilities struct {
	Features       map[string]FeaturePreference `json:"features,omitempty"`
	InterruptTypes []InterruptType              `json:"interruptTypes,omitempty"`
}

func (c *ClientCapabilities) Clone() *ClientCapabilities {
	if c == nil {
		return nil
	}
	cloned := *c
	cloned.Features = maps.Clone(c.Features)
	cloned.InterruptTypes = slices.Clone(c.InterruptTypes)
	return &cloned
}

type FeaturePreference struct {
	Enabled bool `json:"enabled"`
}

type ServerCapabilities struct {
	Scope            string                       `json:"scope"`
	RuntimeTopics    []RuntimeTopic               `json:"runtimeTopics"`
	StreamingMethods []string                     `json:"streamingMethods"`
	Features         map[string]FeatureCapability `json:"features"`
	Limits           RuntimeLimits                `json:"limits"`
}

type FeatureCapability struct {
	Enabled       bool `json:"enabled"`
	ClientOptIn   bool `json:"clientOptIn"`
	RequiredByRun bool `json:"requiredByRun"`
}

func MissingFeatureRequirements(
	advertised map[string]FeatureCapability,
	client *ClientCapabilities,
	required ...string,
) []CapabilityRequirement {
	seen := make(map[string]bool, len(required))
	var missing []CapabilityRequirement
	for _, key := range required {
		if seen[key] {
			continue
		}
		seen[key] = true

		server := advertised[key]
		available := server.Enabled
		if available && server.ClientOptIn {
			available = client != nil && client.Features[key].Enabled
		}
		if !available {
			missing = append(missing, CapabilityRequirement{
				Type: RequirementFeature, Name: key,
			})
		}
	}
	return missing
}

type RuntimeLimits struct {
	WaitMs            int               `json:"waitMs"`
	RequestBytes      int               `json:"requestBytes"`
	UploadBytes       map[string]string `json:"uploadBytes"`
	StagingMs         int64             `json:"stagingMs"`
	ArchiveBytes      string            `json:"archiveBytes"`
	MaxConcurrentRuns *int              `json:"maxConcurrentRuns,omitzero"`
	// After this window the key stays occupied but the reply may be gone.
	ReceiptMs                int64                         `json:"receiptMs"`
	MCPAuthorizationAttempts MCPAuthorizationAttemptLimits `json:"mcpAuthorizationAttempts"`
	RuntimeSubscription      SubscriptionLimits            `json:"runtimeSubscription"`
}

type IdempotencyLimits struct {
	RetentionSeconds int    `json:"retentionSeconds"`
	Namespace        string `json:"namespace"`
}

type MCPAuthorizationAttemptLimits struct {
	RetentionSeconds int `json:"retentionSeconds"`
}

type SubscriptionLimits struct {
	MaxTopics           int   `json:"maxTopics"`
	MaxWatches          int   `json:"maxWatches"`
	MaxPaths            int   `json:"maxPaths"`
	MaxDirectoryEntries int   `json:"maxDirectoryEntries"`
	MaxFileBytes        int64 `json:"maxFileBytes"`
}
