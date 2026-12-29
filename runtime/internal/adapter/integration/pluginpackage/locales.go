package pluginpackage

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func decodeLocale(body []byte, locale plugin.Locale) (map[string]string, error) {
	var messages map[string]string
	if err := framevalue.DecodeValue(body, &messages, locale.Entry); err != nil {
		return nil, err
	}
	if len(messages) == 0 {
		return nil, fmt.Errorf("%s has no messages", locale.Entry)
	}
	if _, exists := messages[""]; exists {
		return nil, fmt.Errorf("%s has a message without a key", locale.Entry)
	}
	return messages, nil
}

func (r *Releases) ReadLocale(ctx context.Context, installation plugin.Installation, locale plugin.Locale) (map[string]string, error) {
	body, err := r.readResource(ctx, installation, locale.Entry, maxManifestBytes)
	if err != nil {
		if frame.ContextError(ctx) != nil {
			return nil, err
		}
		return nil, errors.Join(plugin.ErrUnavailable, err)
	}
	return decodeLocale(body, locale)
}
