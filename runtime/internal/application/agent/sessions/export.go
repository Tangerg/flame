package sessions

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

func (c *Coordinator) ExportSession(ctx context.Context, sessionID identity.SessionID) (PortableSnapshot, error) {
	releaseSession, err := c.ClaimIdleSession(ctx, sessionID)
	if err != nil {
		return PortableSnapshot{}, err
	}
	defer releaseSession()

	snapshot, err := c.snapshots.ReadSnapshot(ctx, sessionID)
	if err != nil {
		return PortableSnapshot{}, err
	}
	portable, err := snapshot.PortableSnapshot()
	if err != nil {
		return PortableSnapshot{}, fmt.Errorf("sessions: prepare portable snapshot: %w", err)
	}
	return portable, nil
}
