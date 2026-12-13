package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-rod/rod/lib/proto"
)

type browser struct {
	ctx            context.Context
	chrome         *chromium
	tab            proto.TargetSessionID
	width, height  int
	scale          float64
	historyVersion uint64
	navigation     event
	watch          chan bool
}

func openBrowser(ctx context.Context, data, executable string, first packet) (_ *browser, err error) {
	chrome, err := startChromium(ctx, data, executable)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, chrome.close())
		}
	}()
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	root := debugger{Client: chrome.client, ctx: startup}
	tab, err := (proto.TargetCreateTarget{URL: "about:blank"}).Call(root)
	if err != nil {
		return nil, fmt.Errorf("open Chrome page: %w", err)
	}
	attached, err := (proto.TargetAttachToTarget{TargetID: tab.TargetID, Flatten: true}).Call(root)
	if err != nil {
		return nil, err
	}
	b := &browser{ctx: ctx, chrome: chrome, tab: attached.SessionID, watch: make(chan bool)}
	err = (proto.BrowserSetDownloadBehavior{Behavior: proto.BrowserSetDownloadBehaviorBehaviorDeny}).Call(root)
	if err != nil {
		return nil, err
	}
	page := b.page(startup)
	if err := (proto.PageEnable{}).Call(page); err != nil {
		return nil, err
	}
	if err := (proto.RuntimeEnable{}).Call(page); err != nil {
		return nil, err
	}
	if err := (proto.NetworkEnable{}).Call(page); err != nil {
		return nil, err
	}
	if err := b.resize(page, first); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *browser) page(ctx context.Context) debugger {
	return debugger{Client: b.chrome.client, ctx: ctx, session: b.tab}
}

func (b *browser) resize(page debugger, p packet) error {
	if p.Width < 1 || p.Height < 1 {
		return errors.New("invalid browser viewport")
	}
	width, height := min(p.Width, 1600), min(p.Height, 1200)
	scale := math.Max(1, math.Min(2, p.Scale))
	if width == b.width && height == b.height && scale == b.scale {
		return nil
	}
	err := (proto.EmulationSetDeviceMetricsOverride{Width: width, Height: height, DeviceScaleFactor: scale}).Call(page)
	if err == nil {
		b.width, b.height, b.scale = width, height, scale
	}
	return err
}

func browserURL(raw string) (*url.URL, error) {
	if len(raw) > 8192 {
		return nil, errors.New("the page address is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("enter an HTTP or HTTPS address without embedded credentials")
	}
	return u, nil
}

func (b *browser) input(ctx context.Context, p packet) (event, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	page := b.page(ctx)
	switch p.Type {
	case "down", "move", "up", "scroll", "inspect":
		if p.Width != b.width || p.Height != b.height {
			return event{}, errors.New("the browser viewport changed")
		}
		fallthrough
	case "key", "text", "selection", "diagnostics":
		if p.Document == 0 || b.chrome.document.Load() != p.Document {
			return event{}, errors.New("the page changed, select the current page again")
		}
	}
	switch p.Type {
	case "watch":
		select {
		case b.watch <- p.Enabled:
			return event{}, nil
		case <-ctx.Done():
			return event{}, ctx.Err()
		}
	case "resize":
		return event{}, b.resize(page, p)
	case "navigate":
		address, err := browserURL(p.URL)
		if err != nil {
			return event{}, err
		}
		navigation, err := (proto.PageNavigate{URL: address.String()}).Call(page)
		if err != nil {
			return event{}, err
		}
		if navigation.ErrorText != "" {
			return event{}, fmt.Errorf("could not load page: %s", navigation.ErrorText)
		}
	case "reload":
		return event{}, (proto.PageReload{}).Call(page)
	case "back", "forward":
		return event{}, navigateHistory(page, p.Type)
	case "inspect", "selection", "diagnostics":
		return b.capture(ctx, p)
	case "down", "up", "move", "scroll":
		return event{}, b.pointer(page, p)
	case "key":
		return event{}, browserKey(page, p)
	case "text":
		return event{}, (proto.InputInsertText{Text: p.Data}).Call(page)
	default:
		return event{}, errors.New("unsupported browser action")
	}
	return event{}, nil
}

func (b *browser) stream(ctx context.Context, emit func(event) error) {
	watching := false
	for {
		var enabled bool
		select {
		case <-ctx.Done():
			return
		case frame, ok := <-b.chrome.frames:
			if !ok || b.present(frame, emit) != nil {
				return
			}
			continue
		case enabled = <-b.watch:
			if enabled == watching {
				continue
			}
		case <-b.chrome.routes:
			if !watching {
				continue
			}
			// History API navigation can change the URL without a repaint.
			// Request a fresh frame instead of relabelling the old image.
			enabled = true
		}
		if err := b.screencast(ctx, watching, enabled); err != nil {
			_ = emit(problem(err))
			return
		}
		watching = enabled
	}
}

func (b *browser) screencast(ctx context.Context, running, enabled bool) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	page := b.page(ctx)
	if running {
		if err := (proto.PageStopScreencast{}).Call(page); err != nil {
			return err
		}
	}
	if !enabled {
		return nil
	}
	return (proto.PageStartScreencast{
		Format: proto.PageStartScreencastFormatJpeg, Quality: new(88),
		MaxWidth: new(2560), MaxHeight: new(1920),
	}).Call(page)
}

// Every frame is acknowledged, even one that cannot be described: Chrome stops
// the screencast while frames stay unacknowledged.
func (b *browser) present(frame screencastFrame, emit func(event) error) error {
	ctx, cancel := context.WithTimeout(b.ctx, 5*time.Second)
	defer cancel()
	page := b.page(ctx)
	// Frames from the initial about:blank can arrive during the first renderer swap.
	if frame.document != 0 && frame.document == b.chrome.document.Load() {
		shown, err := b.describeFrame(page, frame)
		if frame.document == b.chrome.document.Load() {
			if err != nil {
				shown = problem(fmt.Errorf("read page history: %w", err))
			}
			if err := emit(shown); err != nil {
				return err
			}
		}
	}
	return (proto.PageScreencastFrameAck{SessionID: frame.SessionID}).Call(page)
}

// Navigation changes much less often than the picture during a drag or scroll.
func (b *browser) describeFrame(page debugger, frame screencastFrame) (event, error) {
	version := b.chrome.history.Load()
	if b.navigation.URL == "" || b.historyVersion != version {
		history, err := (proto.PageGetNavigationHistory{}).Call(page)
		if err != nil {
			return event{}, err
		}
		if history.CurrentIndex < 0 || history.CurrentIndex >= len(history.Entries) {
			return event{}, errors.New("browser has no current page")
		}
		current := history.Entries[history.CurrentIndex]
		b.navigation = event{Type: "frame", URL: current.URL, Title: current.Title, Back: history.CurrentIndex > 0, Forward: history.CurrentIndex+1 < len(history.Entries)}
		b.historyVersion = version
	}
	shown := b.navigation
	shown.Document = frame.document
	shown.Data = frame.Data
	shown.Width, shown.Height = int(frame.Metadata.DeviceWidth), int(frame.Metadata.DeviceHeight)
	return shown, nil
}

func navigateHistory(page debugger, direction string) error {
	history, err := (proto.PageGetNavigationHistory{}).Call(page)
	if err != nil {
		return err
	}
	target := history.CurrentIndex + 1
	if direction == "back" {
		target = history.CurrentIndex - 1
	}
	if target < 0 || target >= len(history.Entries) {
		return nil
	}
	return (proto.PageNavigateToHistoryEntry{EntryID: history.Entries[target].ID}).Call(page)
}

func (b *browser) pointer(page debugger, p packet) error {
	if p.X < 0 || p.Y < 0 || p.X >= float64(b.width) || p.Y >= float64(b.height) || p.Modifiers < 0 || p.Modifiers > 15 {
		return errors.New("browser pointer fell outside the current viewport")
	}
	action := proto.InputDispatchMouseEvent{X: p.X, Y: p.Y, Modifiers: p.Modifiers}
	if p.Type == "scroll" {
		action.Type = proto.InputDispatchMouseEventTypeMouseWheel
		action.DeltaX, action.DeltaY = math.Max(-1600, math.Min(1600, p.DX)), math.Max(-1600, math.Min(1600, p.DY))
		return action.Call(page)
	}
	if p.Buttons < 0 || p.Buttons > 7 || p.Count < 0 || p.Count > 3 {
		return errors.New("invalid pointer state")
	}
	action.Buttons = &p.Buttons
	switch p.Type {
	case "move":
		action.Type = proto.InputDispatchMouseEventTypeMouseMoved
	case "down", "up":
		switch p.Button {
		case 0:
			action.Button = proto.InputMouseButtonLeft
		case 2:
			action.Button = proto.InputMouseButtonRight
		default:
			return errors.New("unsupported pointer button")
		}
		action.ClickCount = max(1, p.Count)
		action.Type = proto.InputDispatchMouseEventTypeMousePressed
		if p.Type == "up" {
			action.Type = proto.InputDispatchMouseEventTypeMouseReleased
		}
	}
	return action.Call(page)
}

func browserKey(page debugger, p packet) error {
	if len(p.Key) > 40 || len(p.Data) > 40 || p.Modifiers < 0 || p.Modifiers > 15 {
		return errors.New("invalid browser key")
	}
	code := map[string]int{
		"Enter": 13, "Backspace": 8, "Tab": 9, "Escape": 27, "Delete": 46, "Home": 36, "End": 35,
		"ArrowLeft": 37, "ArrowUp": 38, "ArrowRight": 39, "ArrowDown": 40, "PageUp": 33, "PageDown": 34,
	}[p.Key]
	action := proto.InputDispatchKeyEvent{
		Type: proto.InputDispatchKeyEventTypeRawKeyDown, Code: p.Data, Key: p.Key,
		Modifiers: p.Modifiers, WindowsVirtualKeyCode: code,
	}
	if utf8.RuneCountInString(p.Key) == 1 && p.Modifiers&7 == 0 {
		action.Type, action.Text = proto.InputDispatchKeyEventTypeKeyDown, p.Key
	}
	if err := action.Call(page); err != nil {
		return err
	}
	action.Type, action.Text = proto.InputDispatchKeyEventTypeKeyUp, ""
	return action.Call(page)
}

func (b *browser) observe(ctx context.Context) (observation, error) {
	return b.readDocument(ctx, `(document.body?.innerText ?? "").slice(0,12000)`)
}

func (b *browser) readDocument(ctx context.Context, expression string) (observation, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	page := b.page(ctx)
	tree, err := (proto.PageGetFrameTree{}).Call(page)
	if err != nil {
		return observation{}, err
	}
	if tree.FrameTree == nil || tree.FrameTree.Frame == nil {
		return observation{}, errors.New("the browser has no current document")
	}
	world, err := (proto.PageCreateIsolatedWorld{FrameID: tree.FrameTree.Frame.ID, WorldName: "Flame observation"}).Call(page)
	if err != nil {
		return observation{}, err
	}
	result, err := (proto.RuntimeEvaluate{
		Expression:    `({url: location.href, title: document.title.slice(0, 1024), text: ` + expression + `})`,
		ReturnByValue: true,
		ContextID:     world.ExecutionContextID,
	}).Call(page)
	if err != nil {
		return observation{}, err
	}
	if result.ExceptionDetails != nil || result.Result == nil {
		return observation{}, errors.New("the current page could not be inspected")
	}
	var text observation
	if err := result.Result.Value.Unmarshal(&text); err != nil {
		return observation{}, err
	}
	address, err := browserURL(text.URL)
	if err != nil {
		return observation{}, refused("open an HTTP or HTTPS page in the shared browser")
	}
	address.RawQuery, address.Fragment, address.RawFragment, address.ForceQuery = "", "", "", false
	text.URL, text.Text = address.String(), strings.TrimSpace(text.Text)
	return text, nil
}

func (b *browser) close() error { return b.chrome.close() }
