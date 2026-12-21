package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/scope/httpguard"
)

type nativeWindow interface {
	NativeWindow() unsafe.Pointer
}

type workingDirectoryPicker interface {
	ChooseWorkingDirectory() (string, error)
}

type pathOpener interface {
	OpenFile(path string) error
}

type nativeShell struct {
	window        nativeWindow
	reveal        func()
	pathOpener    pathOpener
	directories   workingDirectoryPicker
	exports       exportDestinationPicker
	notifications systemNotifications
}

type DesktopHost struct {
	transfer             exportTransfer
	windowExit           windowExit
	localRuntimeEndpoint string
	localTokenPath       string
	shell                *nativeShell
	notificationsReady   atomic.Bool
	viewLink             atomic.Pointer[bridge.ViewLink]
}

var errShellUnbound = bridge.Reject(bridge.HostUnavailable, errors.New("desktop host: native shell is not bound"))

func newDesktopHost(productRoot, localRuntimeEndpoint string) (*DesktopHost, error) {
	endpoint, err := loopbackRuntimeOrigin(localRuntimeEndpoint)
	if err != nil {
		return nil, fmt.Errorf("desktop host: local runtime endpoint: %w", err)
	}
	dataDirectory, err := localruntime.DataDirectoryUnder(productRoot)
	if err != nil {
		return nil, fmt.Errorf("desktop host: resolve data directory: %w", err)
	}
	return &DesktopHost{
		localRuntimeEndpoint: endpoint,
		localTokenPath:       dataDirectory.LocalTokenPath(),
	}, nil
}

// The frontend grants native filesystem access to exactly this origin, so only a
// loopback IP literal qualifies and host names are never resolved. Errors omit the
// input because it may carry credentials.
func loopbackRuntimeOrigin(raw string) (string, error) {
	endpoint, err := httpguard.ParseEndpoint(raw)
	if err != nil {
		return "", errors.New("must be an absolute http or https URL without credentials")
	}
	if !endpoint.IsOrigin() {
		return "", errors.New("must be an origin without path, query, or fragment")
	}
	if !endpoint.LoopbackIP() {
		return "", errors.New("host must be a loopback IP address")
	}
	if endpoint.URL().Port() == "" {
		return "", errors.New("port must be explicit")
	}
	return endpoint.Origin().String(), nil
}

func (d *DesktopHost) bind(shell nativeShell) error {
	if d.shell != nil {
		return errors.New("desktop host: native shell is already bound")
	}
	if shell.window == nil || shell.reveal == nil || shell.pathOpener == nil ||
		shell.directories == nil || shell.exports == nil || shell.notifications == nil {
		return errors.New("desktop host: native shell is incomplete")
	}
	d.shell = &shell
	return nil
}

func defaultDesktopHost() (*DesktopHost, error) {
	root, err := localruntime.ProductRoot()
	if err != nil {
		return nil, fmt.Errorf("desktop host: %w", err)
	}
	endpoint := os.Getenv("FLAME_LOCAL_RUNTIME_URL")
	if endpoint == "" {
		endpoint = localruntime.DefaultOrigin
	}
	return newDesktopHost(root, endpoint)
}

// Fullscreen transitions rebuild the native titlebar, so cached geometry would be stale.
func (d *DesktopHost) WindowChrome() bridge.WindowChrome {
	if d.shell == nil {
		return bridge.WindowChrome{}
	}
	controlsCentreY, controlsInlineEnd, measured := nativeWindowChrome(d.shell.window.NativeWindow())
	if !measured {
		return bridge.WindowChrome{}
	}
	return bridge.WindowChrome{
		ControlsCentreY:   controlsCentreY,
		ControlsInlineEnd: controlsInlineEnd,
		Measured:          true,
	}
}

func (d *DesktopHost) RevealWindow() error {
	if d.shell == nil {
		return errShellUnbound
	}
	d.shell.reveal()
	return nil
}

func (d *DesktopHost) RevealPath(path string) error {
	if d.shell == nil {
		return errShellUnbound
	}
	clean, info, err := existingAbsolutePath(path)
	if err != nil {
		return fmt.Errorf("desktop host: reveal path: %w", err)
	}
	args := []string{"-R"}
	if info.IsDir() {
		args = []string{"-b", "com.apple.finder"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Launch Finder with the captured path unchanged by environment expansion.
	if err := exec.CommandContext(ctx, "/usr/bin/open", append(args, clean)...).Run(); err != nil {
		return fmt.Errorf("desktop host: reveal path: %w", err)
	}
	return nil
}

func (d *DesktopHost) OpenPath(path string) error {
	if d.shell == nil {
		return errShellUnbound
	}
	clean, _, err := existingAbsolutePath(path)
	if err != nil {
		return fmt.Errorf("desktop host: open path: %w", err)
	}
	if err := d.shell.pathOpener.OpenFile(clean); err != nil {
		return fmt.Errorf("desktop host: open path: %w", err)
	}
	return nil
}

func (d *DesktopHost) OpenTerminal(directory string) error {
	if d.shell == nil {
		return errShellUnbound
	}
	path, info, err := existingAbsolutePath(directory)
	if err != nil {
		return fmt.Errorf("desktop host: open terminal: %w", err)
	}
	// Terminal also opens executable documents. This action can only open directories.
	if !info.IsDir() {
		return bridge.Reject(bridge.LaunchDenied, errors.New("desktop host: terminal requires a directory"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "/usr/bin/open", "-b", "com.apple.Terminal", path).Run(); err != nil {
		return fmt.Errorf("desktop host: open terminal: %w", err)
	}
	return nil
}

func existingAbsolutePath(path string) (string, os.FileInfo, error) {
	if !filepath.IsAbs(path) {
		return "", nil, bridge.Reject(bridge.InvalidArgs, errors.New("path must be absolute"))
	}
	clean := filepath.Clean(path)
	info, err := os.Stat(clean)
	if err != nil {
		return "", nil, bridge.Reject(bridge.PathUnavailable, err)
	}
	return clean, info, nil
}

// An empty selection means cancellation and must not become the process working directory.
func (d *DesktopHost) ChooseWorkingDirectory() (string, error) {
	if d.shell == nil {
		return "", errShellUnbound
	}
	selected, err := d.shell.directories.ChooseWorkingDirectory()
	if err != nil {
		return "", fmt.Errorf("desktop host: choose working directory: %w", err)
	}
	if selected == "" {
		return "", nil
	}
	absolute, info, err := existingAbsolutePath(selected)
	if err != nil {
		return "", fmt.Errorf("desktop host: inspect working directory: %w", err)
	}
	if !info.IsDir() {
		return "", bridge.Reject(bridge.PathUnavailable, errors.New("desktop host: selection is not a directory"))
	}
	return absolute, nil
}

func (d *DesktopHost) Bootstrap() (bridge.DesktopBootstrap, error) {
	token, err := d.localToken()
	if err != nil {
		return bridge.DesktopBootstrap{}, bridge.Reject(bridge.RuntimeUnavailable, err)
	}
	return bridge.DesktopBootstrap{
		LocalRuntime: bridge.LocalRuntimeConnection{Endpoint: d.localRuntimeEndpoint, LocalToken: token},
	}, nil
}

func (d *DesktopHost) localToken() (string, error) {
	token, err := localruntime.ReadToken(d.localTokenPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("desktop host: read local runtime token: %w", err)
	}
	return token.Value(), nil
}

func (d *DesktopHost) BeginFileSave(name string, size int) (string, error) {
	if d.shell == nil {
		return "", errShellUnbound
	}
	return d.transfer.begin(name, size, d.shell.exports)
}

func (d *DesktopHost) AppendFileSave(id string, offset int, encoded string) error {
	return d.transfer.appendChunk(id, offset, encoded)
}

func (d *DesktopHost) FinishFileSave(id string) error { return d.transfer.finish(id) }
func (d *DesktopHost) CancelFileSave(id string) error { return d.transfer.cancel(id) }
