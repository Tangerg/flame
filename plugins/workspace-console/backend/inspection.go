package main

import (
	"context"
	jsonv1 "encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/go-rod/rod/lib/proto"
)

// Keep only a bounded page-local preview. No headers, bodies or API responses.
type browserDiagnostics struct {
	mu    sync.Mutex
	lines []string
}

func (d *browserDiagnostics) reset() {
	d.mu.Lock()
	d.lines = nil
	d.mu.Unlock()
}

func (d *browserDiagnostics) text() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return strings.Join(d.lines, "\n")
}

func (d *browserDiagnostics) record(method string, data jsonv1.RawMessage) {
	var message string
	switch method {
	case "Runtime.consoleAPICalled":
		var entry proto.RuntimeConsoleAPICalled
		if jsonv1.Unmarshal(data, &entry) != nil || (entry.Type != proto.RuntimeConsoleAPICalledTypeError && entry.Type != proto.RuntimeConsoleAPICalledTypeWarning) {
			return
		}
		parts := []string{string(entry.Type)}
		for _, arg := range entry.Args {
			if arg == nil {
				continue
			}
			value := arg.Description
			if arg.Type == proto.RuntimeRemoteObjectTypeString {
				value = arg.Value.Str()
			}
			if value != "" {
				parts = append(parts, value)
			}
		}
		message = strings.Join(parts, " ")
	case "Runtime.exceptionThrown":
		var entry proto.RuntimeExceptionThrown
		if jsonv1.Unmarshal(data, &entry) != nil || entry.ExceptionDetails == nil {
			return
		}
		details := entry.ExceptionDetails
		message = details.Text
		if details.Exception != nil {
			message += " " + details.Exception.Description
		}
	case "Network.responseReceived":
		var entry proto.NetworkResponseReceived
		if jsonv1.Unmarshal(data, &entry) != nil || entry.Response == nil || entry.Response.Status < 400 {
			return
		}
		address, err := browserURL(entry.Response.URL)
		if err != nil {
			return
		}
		message = fmt.Sprintf("HTTP %d %s://%s%s", entry.Response.Status, address.Scheme, address.Host, address.EscapedPath())
	case "Network.loadingFailed":
		var entry proto.NetworkLoadingFailed
		if jsonv1.Unmarshal(data, &entry) != nil || entry.Canceled {
			return
		}
		message = string(entry.Type) + " " + entry.ErrorText
	}
	if message == "" {
		return
	}
	if len(message) > 1024 {
		message = strings.ToValidUTF8(message[:1024], "") + "…"
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lines = append(d.lines, message)
	if len(d.lines) > 24 {
		d.lines = d.lines[1:]
	}
}

const elementDetails = `((x,y)=>{
 const e=document.elementFromPoint(x,y);
 if(!e)return "";
 const r=e.getBoundingClientRect();
 const style=getComputedStyle(e);
 return JSON.stringify({
   tag:e.localName,id:e.id.slice(0,200),role:e.getAttribute("role"),
   label:e.getAttribute("aria-label")||e.getAttribute("alt")||e.getAttribute("title"),
   text:(e.innerText||"").trim().slice(0,1000),
   bounds:[r.x,r.y,r.width,r.height].map(Math.round),
   display:style.display,color:style.color,background:style.backgroundColor,
   font:style.font,padding:style.padding,margin:style.margin
 },null,2).slice(0,4000);
})(%f,%f)`

func (b *browser) capture(ctx context.Context, p packet) (event, error) {
	expression := `""`
	switch p.Type {
	case packetInspect:
		if p.X < 0 || p.Y < 0 || p.X >= float64(b.width) || p.Y >= float64(b.height) {
			return event{}, reject(inputDenied, "select an element inside the page")
		}
		expression = fmt.Sprintf(elementDetails, p.X, p.Y)
	case packetSelection:
		expression = `String(window.getSelection()??"").slice(0,12000)`
	}
	value, err := b.readDocument(ctx, expression)
	if err != nil {
		return event{}, err
	}
	if p.Type == packetDiagnostics {
		value.Text = b.chrome.diagnostics.text()
	}
	if p.Document != b.chrome.document.Load() {
		return event{}, reject(staleDocument, "the selected page changed")
	}
	return event{Type: eventSnapshot, Scope: p.Type, Document: p.Document, URL: value.URL, Title: value.Title, Data: value.Text}, nil
}
