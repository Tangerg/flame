package delivery

import (
	"context"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) Discover(_ context.Context) (*protocol.DiscoverResponse, error) {
	methods := make([]string, 0, len(contract.names))
	for _, name := range contract.names {
		methods = append(methods, name.String())
	}
	return &protocol.DiscoverResponse{
		Methods:            methods,
		ServerTime:         time.Now().UTC(),
		Revision:           protocol.Version,
		ServerInfo:         s.serverInfo,
		ServerCapabilities: s.capabilities(),
	}, nil
}
