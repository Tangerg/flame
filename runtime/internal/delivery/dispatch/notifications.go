package dispatch

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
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
	NotificationShellGap          = "shell.gap"
	NotificationPluginChunk       = "plugin.chunk"
	NotificationPluginResult      = "plugin.result"
)

func frameOperationEvent(event any) (StreamFrame, bool) {
	switch typed := event.(type) {
	case protocol.SessionEvent:
		if typed.Preview != nil {
			notification, err := protocol.NewRPCNotification(NotificationSessionPreview, typed.Preview)
			return StreamFrame{Notification: notification}, err == nil
		}
		if typed.PreviewEnd != nil {
			notification, err := protocol.NewRPCNotification(NotificationSessionPreviewEnd, typed.PreviewEnd)
			return StreamFrame{Notification: notification}, err == nil
		}
		if typed.Change != nil && typed.Reset == nil {
			notification, err := protocol.NewRPCNotification(NotificationSessionChange, typed.Change)
			return StreamFrame{Notification: notification, SSEID: typed.Change.Cursor}, err == nil
		}
		if typed.Change == nil && typed.Reset != nil {
			notification, err := protocol.NewRPCNotification(NotificationSessionReset, typed.Reset)
			return StreamFrame{Notification: notification}, err == nil
		}
		return StreamFrame{}, false
	case protocol.CatalogEvent:
		if typed.Invalidate != nil && typed.Resync == nil {
			notification, err := protocol.NewRPCNotification(NotificationCatalogInvalidate, typed.Invalidate)
			return StreamFrame{Notification: notification}, err == nil
		}
		if typed.Resync != nil && typed.Invalidate == nil {
			notification, err := protocol.NewRPCNotification(NotificationCatalogResync, typed.Resync)
			return StreamFrame{Notification: notification}, err == nil
		}
		return StreamFrame{}, false
	case protocol.ShellEvent:
		switch {
		case typed.Data != nil && typed.Exit == nil && typed.Gap == nil:
			notification, err := protocol.NewRPCNotification(NotificationShellData, typed.Data)
			return StreamFrame{Notification: notification}, err == nil
		case typed.Exit != nil && typed.Data == nil && typed.Gap == nil:
			notification, err := protocol.NewRPCNotification(NotificationShellExit, typed.Exit)
			return StreamFrame{Notification: notification}, err == nil
		case typed.Gap != nil && typed.Exit == nil && typed.Data == nil:
			notification, err := protocol.NewRPCNotification(NotificationShellGap, typed.Gap)
			return StreamFrame{Notification: notification}, err == nil
		default:
			return StreamFrame{}, false
		}
	case protocol.PluginStreamEvent:
		if typed.Chunk != nil && typed.Result == nil {
			notification, err := protocol.NewRPCNotification(NotificationPluginChunk, typed.Chunk)
			return StreamFrame{Notification: notification}, err == nil
		}
		if typed.Result != nil && typed.Chunk == nil {
			notification, err := protocol.NewRPCNotification(NotificationPluginResult, typed.Result)
			return StreamFrame{Notification: notification}, err == nil
		}
		return StreamFrame{}, false
	default:
		return StreamFrame{}, false
	}
}
