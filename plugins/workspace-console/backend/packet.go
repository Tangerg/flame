package main

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"

	"github.com/coder/websocket"
)

type packetType string

const (
	packetOpen        packetType = "open"
	packetResize      packetType = "resize"
	packetInput       packetType = "input"
	packetAck         packetType = "ack"
	packetDetach      packetType = "detach"
	packetStop        packetType = "stop"
	packetShare       packetType = "share"
	packetWatch       packetType = "watch"
	packetNavigate    packetType = "navigate"
	packetReload      packetType = "reload"
	packetBack        packetType = "back"
	packetForward     packetType = "forward"
	packetText        packetType = "text"
	packetKey         packetType = "key"
	packetMove        packetType = "move"
	packetDown        packetType = "down"
	packetUp          packetType = "up"
	packetScroll      packetType = "scroll"
	packetInspect     packetType = "inspect"
	packetSelection   packetType = "selection"
	packetDiagnostics packetType = "diagnostics"
)

type eventType string

const (
	eventReady    eventType = "ready"
	eventOutput   eventType = "output"
	eventExit     eventType = "exit"
	eventError    eventType = "error"
	eventShared   eventType = "shared"
	eventSnapshot eventType = "snapshot"
	eventFrame    eventType = "frame"
	eventScreen   eventType = "screen"
)

type channelCode string

const (
	invalidPacket      channelCode = "invalid_packet"
	surfaceUnavailable channelCode = "surface_unavailable"
	staleDocument      channelCode = "stale_document"
	resumeDenied       channelCode = "resume_denied"
	inputDenied        channelCode = "input_denied"
	navigationFailed   channelCode = "navigation_failed"
	navigationTimeout  channelCode = "navigation_timeout"
	surfaceFailed      channelCode = "surface_failed"
)

type channelError struct {
	code    channelCode
	message string
}

func (e *channelError) Error() string { return e.message }

func reject(code channelCode, message string) error { return &channelError{code, message} }

type packet struct {
	Button    int
	Document  uint64
	Buttons   int
	Count     int
	Resume    string
	Seq       uint64
	Type      packetType
	Data      string
	Key       string
	URL       string
	Width     int
	Height    int
	X         float64
	Y         float64
	DX        float64
	DY        float64
	Modifiers int
	Enabled   bool
}

type event struct {
	Code        channelCode `json:"code,omitempty"`
	Document    uint64      `json:"document,omitempty"`
	Scope       packetType  `json:"scope,omitempty"`
	Resume      string      `json:"resume,omitempty"`
	Seq         uint64      `json:"seq,omitempty"`
	Type        eventType   `json:"type"`
	Data        string      `json:"data,omitempty"`
	Message     string      `json:"message,omitempty"`
	ExitCode    *int        `json:"exitCode,omitempty"`
	Reference   string      `json:"reference,omitempty"`
	URL         string      `json:"url,omitempty"`
	Title       string      `json:"title,omitempty"`
	Width       int         `json:"width,omitempty"`
	Height      int         `json:"height,omitempty"`
	Back        bool        `json:"back,omitempty"`
	Forward     bool        `json:"forward,omitempty"`
	Unreachable bool        `json:"unreachable,omitempty"`
}

func problem(err error) event {
	code := surfaceFailed
	if problem, ok := errors.AsType[*channelError](err); ok {
		code = problem.code
	}
	return event{Type: eventError, Code: code, Message: err.Error()}
}

var errInvalidPacket = reject(invalidPacket, "invalid workspace channel packet")

// Missing values must not turn into real clicks, key modifiers, or revocations.
func readPacket(ctx context.Context, conn *websocket.Conn) (packet, error) {
	kind, data, err := conn.Read(ctx)
	if err != nil {
		return packet{}, err
	}
	var fields map[string]jsontext.Value
	if kind != websocket.MessageText || json.Unmarshal(data, &fields) != nil {
		return packet{}, errInvalidPacket
	}
	read := func(name string, dest any) {
		raw := fields[name]
		if raw.Kind() == 'n' || json.Unmarshal(raw, dest) != nil {
			err = errInvalidPacket
		}
		delete(fields, name)
	}
	optional := func(name string, dest any) {
		if _, ok := fields[name]; ok {
			read(name, dest)
		}
	}
	var p packet
	read("type", &p.Type)
	size := func() { read("width", &p.Width); read("height", &p.Height) }
	position := func() { size(); read("x", &p.X); read("y", &p.Y); read("document", &p.Document) }
	switch p.Type {
	case packetOpen, packetResize:
		size()
		if p.Type == packetOpen {
			optional("resume", &p.Resume)
		}
	case packetInput:
		read("data", &p.Data)
	case packetAck:
		read("seq", &p.Seq)
		if p.Seq == 0 {
			err = errInvalidPacket
		}
	case packetDetach, packetStop, packetReload, packetBack, packetForward:
	case packetNavigate:
		read("url", &p.URL)
	case packetText, packetKey:
		read("data", &p.Data)
		read("document", &p.Document)
		if p.Type == packetKey {
			read("key", &p.Key)
			read("modifiers", &p.Modifiers)
		}
	case packetMove, packetDown, packetUp:
		position()
		optional("button", &p.Button)
		read("buttons", &p.Buttons)
		read("count", &p.Count)
		read("modifiers", &p.Modifiers)
	case packetInspect:
		position()
	case packetScroll:
		position()
		read("dx", &p.DX)
		read("dy", &p.DY)
		read("modifiers", &p.Modifiers)
	case packetSelection, packetDiagnostics:
		read("document", &p.Document)
	case packetShare, packetWatch:
		read("enabled", &p.Enabled)
		optional("document", &p.Document)
	default:
		return packet{}, errInvalidPacket
	}
	if err != nil || len(fields) != 0 || p.Width < 0 || p.Height < 0 || p.Modifiers < 0 || p.Buttons < 0 || p.Count < 0 {
		return packet{}, errInvalidPacket
	}
	return p, nil
}
