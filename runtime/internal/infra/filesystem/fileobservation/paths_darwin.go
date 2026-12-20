package fileobservation

import (
	"errors"
	"os"
	"runtime"
	"sync"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/unix"
)

const shutdownHint = 1

type pathBinding struct {
	fd       int
	identity *byte
	pin      runtime.Pinner
}

func (b *pathBinding) close() error {
	err := unix.Close(b.fd)
	b.pin.Unpin()
	return err
}

type pathHints struct {
	mu              sync.Mutex
	queue           int
	paths           map[string]*pathBinding
	pathsByIdentity map[*byte]string
	events          chan fsnotify.Event
	errors          chan error
	done            chan struct{}
	exited          chan struct{}
	closeOnce       sync.Once
	closeErr        error
}

func NewPathWatcher() (PathWatcher, error) {
	queue, err := unix.Kqueue()
	if err != nil {
		return PathWatcher{}, err
	}
	unix.CloseOnExec(queue)
	_, err = unix.Kevent(queue, []unix.Kevent_t{{Ident: shutdownHint, Filter: unix.EVFILT_USER, Flags: unix.EV_ADD | unix.EV_CLEAR}}, nil, nil)
	if err != nil {
		return PathWatcher{}, errors.Join(err, unix.Close(queue))
	}
	hints := &pathHints{
		queue:           queue,
		paths:           make(map[string]*pathBinding),
		pathsByIdentity: make(map[*byte]string),
		events:          make(chan fsnotify.Event),
		errors:          make(chan error),
		done:            make(chan struct{}),
		exited:          make(chan struct{}),
	}
	go hints.run()
	return PathWatcher{registry: hints, Events: hints.events, Errors: hints.errors}, nil
}

func (d *pathHints) Add(path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	select {
	case <-d.done:
		return fsnotify.ErrClosed
	default:
	}
	if _, present := d.paths[path]; present {
		return nil
	}
	// The entry may have been replaced with a FIFO since the scan.
	fd, err := unix.Open(path, unix.O_EVTONLY|unix.O_CLOEXEC|unix.O_SYMLINK|unix.O_NONBLOCK, 0)
	if err != nil {
		return &os.PathError{Op: "watch", Path: path, Err: err}
	}
	binding := &pathBinding{fd: fd, identity: new(byte)}
	binding.pin.Pin(binding.identity)
	event := unix.Kevent_t{Ident: uint64(fd), Filter: unix.EVFILT_VNODE, Flags: unix.EV_ADD | unix.EV_CLEAR, Fflags: unix.NOTE_WRITE | unix.NOTE_DELETE | unix.NOTE_RENAME | unix.NOTE_ATTRIB | unix.NOTE_REVOKE, Udata: binding.identity}
	if _, err := unix.Kevent(d.queue, []unix.Kevent_t{event}, nil, nil); err != nil {
		return errors.Join(err, binding.close())
	}
	d.paths[path] = binding
	d.pathsByIdentity[binding.identity] = path
	return nil
}

func metadataWatchPath(path string, _ os.FileMode) string { return path }

func registrationPath(event fsnotify.Event) string { return event.Name }

func (d *pathHints) Remove(path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	binding, present := d.paths[path]
	if !present {
		return fsnotify.ErrNonExistentWatch
	}
	return d.removeLocked(path, binding)
}

func (d *pathHints) WatchList() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	paths := make([]string, 0, len(d.paths))
	for path := range d.paths {
		paths = append(paths, path)
	}
	return paths
}

func (d *pathHints) run() {
	defer close(d.exited)
	defer close(d.events)
	defer close(d.errors)
	events := make([]unix.Kevent_t, 16)
	for {
		count, err := unix.Kevent(d.queue, nil, events, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			d.report(err)
			return
		}
		for _, event := range events[:count] {
			if !d.handle(event) {
				return
			}
		}
	}
}

func (d *pathHints) handle(event unix.Kevent_t) bool {
	select {
	case <-d.done:
		return false
	default:
	}
	if event.Flags&unix.EV_ERROR != 0 && event.Data != 0 {
		d.report(unix.Errno(event.Data))
		return false
	}
	if event.Filter == unix.EVFILT_USER {
		return true
	}
	retired := event.Fflags&(unix.NOTE_DELETE|unix.NOTE_RENAME|unix.NOTE_REVOKE) != 0
	path, err := d.pathForHint(event.Udata, retired)
	if err != nil && !d.report(err) {
		return false
	}
	if path == "" {
		return true
	}
	hint := fsnotify.Event{Name: path}
	if event.Fflags&unix.NOTE_RENAME != 0 {
		hint.Op |= fsnotify.Rename
	}
	if event.Fflags&(unix.NOTE_DELETE|unix.NOTE_REVOKE) != 0 {
		hint.Op |= fsnotify.Remove
	}
	select {
	case d.events <- hint:
		return true
	case <-d.done:
		return false
	}
}

func (d *pathHints) pathForHint(identity *byte, retired bool) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	path, present := d.pathsByIdentity[identity]
	if present && retired {
		return path, d.removeLocked(path, d.paths[path])
	}
	return path, nil
}

func (d *pathHints) removeLocked(path string, binding *pathBinding) error {
	delete(d.paths, path)
	delete(d.pathsByIdentity, binding.identity)
	return binding.close()
}

func (d *pathHints) report(err error) bool {
	select {
	case d.errors <- err:
		return true
	case <-d.done:
		return false
	}
}

func (d *pathHints) wake() error {
	for {
		_, err := unix.Kevent(d.queue, []unix.Kevent_t{{Ident: shutdownHint, Filter: unix.EVFILT_USER, Fflags: unix.NOTE_TRIGGER}}, nil, nil)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

func (d *pathHints) Close() error {
	d.closeOnce.Do(func() {
		d.mu.Lock()
		close(d.done)
		wakeErr := d.wake()
		d.mu.Unlock()
		<-d.exited
		d.mu.Lock()
		defer d.mu.Unlock()
		var errs []error
		errs = append(errs, wakeErr)
		for path, binding := range d.paths {
			errs = append(errs, d.removeLocked(path, binding))
		}
		d.closeErr = errors.Join(append(errs, unix.Close(d.queue))...)
	})
	return d.closeErr
}
