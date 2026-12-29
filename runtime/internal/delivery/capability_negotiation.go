package delivery

import (
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var requestFeatures = wireVocabulary[run.InterruptType, string]{
	{run.InterruptApproval, protocol.FeatureApproval},
	{run.InterruptQuestion, protocol.FeatureQuestion},
}

func (h *handler) runCapabilities() run.Capabilities {
	enabled := h.featureKeys()
	caps := run.Capabilities{ChildRuns: slices.Contains(enabled, protocol.FeatureChildRuns)}
	for _, entry := range requestFeatures {
		if slices.Contains(enabled, entry.wire) {
			caps.InterruptTypes = append(caps.InterruptTypes, entry.domain)
		}
	}
	return caps.Normalized()
}

func requiredRunFeatures(value run.Capabilities) []string {
	required := make([]string, 0, 1+len(value.InterruptTypes))
	if value.ChildRuns {
		required = append(required, protocol.FeatureChildRuns)
	}
	for _, interruptType := range value.InterruptTypes {
		required = append(required, requestFeatures.mustWire(interruptType))
	}
	return required
}

func capabilityGap(missing run.Capabilities) protocol.Failure {
	return unavailableFeatures(requiredRunFeatures(missing))
}

func unavailableFeatures(missing []string) protocol.Failure {
	return protocol.NewFailure(protocol.ErrCapabilityUnavailable, "required features unavailable: "+strings.Join(missing, ", "))
}

func missingFeatures(enabled, required []string) []string {
	var missing []string
	for _, key := range required {
		if !slices.Contains(enabled, key) {
			missing = append(missing, key)
		}
	}
	return missing
}
