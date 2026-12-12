package backend

import (
	"context"
	"sync"

	framehost "github.com/Tangerg/frame/sdk/go/host"
	"github.com/Tangerg/frame/sdk/go/managed"
)

// A managed unit has one process slot. Frame exposes its identity and
// cancellation at setup, while a Use names just the unit it holds.
type Driver struct {
	*managed.Driver
	mu        sync.Mutex
	processes map[framehost.UnitRef]processInstance
}

type processInstance struct {
	id   string
	done <-chan struct{}
}

func NewDriver(driver *managed.Driver) *Driver {
	return &Driver{Driver: driver, processes: make(map[framehost.UnitRef]processInstance)}
}

func (d *Driver) Prepare(ctx context.Context, setup framehost.Setup) ([]framehost.ExportValue, error) {
	exports, err := d.Driver.Prepare(ctx, setup)
	if err != nil {
		return nil, err
	}
	source := setup.Binding().Source
	_, err = setup.Cleanup("backend instance", func() error {
		d.mu.Lock()
		defer d.mu.Unlock()
		delete(d.processes, source)
		return nil
	})
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.processes[source] = processInstance{id: setup.InstanceID(), done: setup.Lifetime().Context().Done()}
	d.mu.Unlock()
	return exports, nil
}

func (d *Driver) process(ctx context.Context, use framehost.Use, source framehost.UnitRef) (processInstance, error) {
	// Pin this Use through the lookup so a successor cannot occupy its slot.
	work, err := use.Enter(ctx)
	if err != nil {
		return processInstance{}, err
	}
	defer work.Finish()
	d.mu.Lock()
	defer d.mu.Unlock()
	p, ok := d.processes[source]
	if !ok {
		return processInstance{}, ErrUnavailable
	}
	return p, nil
}
