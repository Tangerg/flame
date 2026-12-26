package dispatch

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
)

const (
	NotificationStreamError       = "stream.error"
	NotificationSessionPreview    = "session.preview"
	NotificationSessionPreviewEnd = "session.previewEnd"
	NotificationSessionChange     = "session.change"
	NotificationSessionReset      = "session.reset"
	NotificationCatalogInvalidate = "catalog.invalidate"
	NotificationCatalogResync     = "catalog.resync"
	NotificationShellData         = "shell.data"
	NotificationShellExit         = "shell.exit"
	NotificationPluginChunk       = "plugin.chunk"
	NotificationPluginResult      = "plugin.result"
)

func eventNotification(event any) (jsonrpc.Message, bool) {
	switch typed := event.(type) {
	case protocol.SessionEvent:
		if typed.Preview != nil {
			notification, err := protocol.NewRPCNotification(NotificationSessionPreview, typed.Preview)
			return notification, err == nil
		}
		if typed.PreviewEnd != nil {
			notification, err := protocol.NewRPCNotification(NotificationSessionPreviewEnd, typed.PreviewEnd)
			return notification, err == nil
		}
		if typed.Change != nil && typed.Reset == nil {
			notification, err := protocol.NewRPCNotification(NotificationSessionChange, typed.Change)
			return notification, err == nil
		}
		if typed.Change == nil && typed.Reset != nil {
			notification, err := protocol.NewRPCNotification(NotificationSessionReset, typed.Reset)
			return notification, err == nil
		}
		return nil, false
	case protocol.CatalogEvent:
		if typed.Invalidate != nil && typed.Resync == nil {
			notification, err := protocol.NewRPCNotification(NotificationCatalogInvalidate, typed.Invalidate)
			return notification, err == nil
		}
		if typed.Resync != nil && typed.Invalidate == nil {
			notification, err := protocol.NewRPCNotification(NotificationCatalogResync, typed.Resync)
			return notification, err == nil
		}
		return nil, false
	case protocol.ShellEvent:
		switch {
		case typed.Data != nil && typed.Exit == nil:
			notification, err := protocol.NewRPCNotification(NotificationShellData, typed.Data)
			return notification, err == nil
		case typed.Exit != nil && typed.Data == nil:
			notification, err := protocol.NewRPCNotification(NotificationShellExit, typed.Exit)
			return notification, err == nil
		default:
			return nil, false
		}
	case protocol.PluginStreamEvent:
		if typed.Chunk != nil && typed.Result == nil {
			notification, err := protocol.NewRPCNotification(NotificationPluginChunk, typed.Chunk)
			return notification, err == nil
		}
		if typed.Result != nil && typed.Chunk == nil {
			notification, err := protocol.NewRPCNotification(NotificationPluginResult, typed.Result)
			return notification, err == nil
		}
		return nil, false
	default:
		return nil, false
	}
}
