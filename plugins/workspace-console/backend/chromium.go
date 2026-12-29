package main

import (
	"bufio"
	"context"
	jsonv1 "encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Tangerg/flame/sdk/go/environment"
	"github.com/Tangerg/flame/sdk/go/procgroup"
	"github.com/go-rod/rod/lib/cdp"
	"github.com/go-rod/rod/lib/proto"
)

type chromePipe struct {
	reader *bufio.Reader
	writer *os.File
	mu     sync.Mutex
}

func (p *chromePipe) Send(data []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.writer.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return err
	}
	_, err := p.writer.Write(append(data, 0))
	return err
}

func (p *chromePipe) Read() ([]byte, error) {
	var data []byte
	for {
		part, err := p.reader.ReadSlice(0)
		if len(data)+len(part) > 8<<20 {
			return nil, errors.New("browser protocol response exceeds the frame limit")
		}
		data = append(data, part...)
		if err == nil {
			return data[:len(data)-1], nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, err
		}
	}
}

type chromium struct {
	stop          func() error
	exited        chan error
	reader, input *os.File
	directory     string
	client        *cdp.Client
	frames        chan screencastFrame
	routes        chan struct{}
	rendererReady chan struct{}
	document      atomic.Uint64
	history       atomic.Uint64
	diagnostics   browserDiagnostics
}

// Data stays Chrome's base64 text so a frame reaches the view without being
// decoded and encoded again.
type screencastFrame struct {
	document    uint64
	unreachable bool
	Data        string `json:"data"`
	Metadata    struct {
		DeviceWidth  float64 `json:"deviceWidth"`
		DeviceHeight float64 `json:"deviceHeight"`
	} `json:"metadata"`
	SessionID int `json:"sessionId"`
}

// Chrome holds back further frames until a few are acknowledged, so the buffer
// never fills. The consumer acknowledges them: a call made from the event loop
// would wait for a response that only the event loop can deliver.
const screencastFramesInFlight = 4

func chromeExecutable(configured string) (string, error) {
	if configured != "" {
		if !filepath.IsAbs(configured) {
			return "", errors.New("configure Chrome with an absolute executable path")
		}
		return configured, nil
	}
	if runtime.GOOS == "darwin" {
		const chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
		if _, err := os.Stat(chrome); err == nil {
			return chrome, nil
		}
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("install Chrome or configure its executable in the Workspace Console plugin")
}

func startChromium(data, configured string) (_ *chromium, err error) {
	executable, err := chromeExecutable(configured)
	if err != nil {
		return nil, err
	}
	directory, err := os.MkdirTemp(data, "browser-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(directory))
		}
	}()
	commands, input, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer commands.Close()
	reader, replies, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, input.Close())
	}
	defer replies.Close()

	// Chrome's control channel is inherited by the child. Websites and other
	// processes cannot connect to a listening DevTools port.
	// The channel cancels its readers before closing the surface. The surface
	// owns Chrome until the browser has had a chance to close its profile.
	cmd := exec.Command(executable, //nolint:noctx
		"--headless", "--remote-debugging-pipe", "--user-data-dir="+directory,
		"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-extensions", "--disable-sync", "--no-startup-window",
	)
	cmd.Env = environment.Account(os.Environ())
	cmd.ExtraFiles = []*os.File{commands, replies}
	stop := procgroup.Prepare(cmd)
	if err := cmd.Start(); err != nil {
		return nil, errors.Join(fmt.Errorf("start Chrome: %w", err), reader.Close(), input.Close())
	}
	client := cdp.New().Start(&chromePipe{reader: bufio.NewReader(reader), writer: input})
	process := &chromium{
		stop: stop, reader: reader, input: input, directory: directory, client: client,
		exited: make(chan error, 1), frames: make(chan screencastFrame, screencastFramesInFlight),
		routes: make(chan struct{}, 1), rendererReady: make(chan struct{}, 1),
	}
	go func() {
		defer close(process.frames)
		var mainFrame proto.PageFrameID
		var unreachable bool
		for e := range client.Event() {
			switch e.Method {
			case "Page.frameNavigated":
				var navigation proto.PageFrameNavigated
				if jsonv1.Unmarshal(e.Params, &navigation) == nil && navigation.Frame != nil && navigation.Frame.ParentID == "" {
					mainFrame = navigation.Frame.ID
					unreachable = navigation.Frame.UnreachableURL != ""
					process.navigated()
				}
			case "Runtime.executionContextCreated":
				var created proto.RuntimeExecutionContextCreated
				if mainFrame == "" || jsonv1.Unmarshal(e.Params, &created) != nil || created.Context == nil {
					continue
				}
				aux := created.Context.AuxData
				if aux["isDefault"].Bool() && aux["frameId"].Str() == string(mainFrame) {
					select {
					case process.rendererReady <- struct{}{}:
					default:
					}
				}
			case "Page.navigatedWithinDocument":
				var navigation proto.PageNavigatedWithinDocument
				if jsonv1.Unmarshal(e.Params, &navigation) == nil && mainFrame != "" && navigation.FrameID == mainFrame {
					process.navigated()
					select {
					case process.routes <- struct{}{}:
					default:
					}
				}
			case "Page.loadEventFired", "Page.domContentEventFired":
				process.history.Add(1)
			case "Runtime.consoleAPICalled", "Runtime.exceptionThrown", "Network.responseReceived", "Network.loadingFailed":
				process.diagnostics.record(e.Method, e.Params)
			}
			var frame screencastFrame
			if e.Method == "Page.screencastFrame" && jsonv1.Unmarshal(e.Params, &frame) == nil {
				frame.document = process.document.Load()
				frame.unreachable = unreachable
				select {
				case process.frames <- frame:
				default:
				}
			}
		}
	}()
	go func() {
		process.exited <- errors.Join(cmd.Wait(), stop())
	}()
	return process, nil
}

func (c *chromium) navigated() {
	c.document.Add(1)
	c.history.Add(1)
	c.diagnostics.reset()
}

type debugger struct {
	*cdp.Client
	ctx     context.Context
	session proto.TargetSessionID
}

func (d debugger) GetSessionID() proto.TargetSessionID { return d.session }
func (d debugger) GetContext() context.Context         { return d.ctx }

func (c *chromium) close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = (proto.BrowserClose{}).Call(debugger{Client: c.client, ctx: ctx})
	var err error
	select {
	case err = <-c.exited:
	case <-ctx.Done():
		// After a forced stop the exit signal is expected.
		err = c.stop()
		<-c.exited
	}
	return errors.Join(err, c.input.Close(), c.reader.Close(), os.RemoveAll(c.directory))
}
