package backend

import (
	"context"
	"errors"
	"sync"

	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/frame/runtime/managed"
	frame "github.com/Tangerg/frame/sdk/go"
)

// Processes drives the process of every backend. Frame's Host can only retire
// an instance, which waits for its calls. One that never returns needs the end
// that a dead process brings to it.
type Processes struct {
	*managed.Driver
	mu        sync.Mutex
	instances map[string]frame.Lifetime
}

func NewProcesses(driver *managed.Driver) (*Processes, error) {
	if driver == nil {
		return nil, errors.New("backend: processes require their driver")
	}
	return &Processes{Driver: driver, instances: map[string]frame.Lifetime{}}, nil
}

func (p *Processes) Prepare(ctx context.Context, setup framehost.Setup) ([]frame.ExportValue, error) {
	id := setup.InstanceID()
	if _, err := setup.Cleanup("backend instance", func() error {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.instances, id)
		return nil
	}); err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.instances[id] = setup.Lifetime()
	p.mu.Unlock()
	return p.Driver.Prepare(ctx, setup)
}

// End cuts off the calls into an instance and into its consumers, and so lets
// Frame retire them.
func (p *Processes) End(id string, cause error) { p.lifetime(id).Cancel(cause) }

func (p *Processes) lifetime(id string) frame.Lifetime {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.instances[id]
}
