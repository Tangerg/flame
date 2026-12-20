package dispatch

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/go-sdk/jsonrpc"
)

const notificationNamespace = "notifications."

const (
	NotificationSessionPreview    = "session.preview"
	NotificationSessionPreviewEnd = "session.previewEnd"
	NotificationSessionChange     = "session.change"
	NotificationSessionReset      = "session.reset"
	NotificationRuntimeEvent      = notificationNamespace + "runtime.event"
	NotificationShellOutput       = notificationNamespace + "shell.output"
	NotificationPluginStream      = notificationNamespace + "plugin.stream"
)

func encodeRuntimeEvent(event protocol.RuntimeEvent) (jsonrpc.Message, error) {
	return protocol.NewRPCNotification(NotificationRuntimeEvent, protocol.RuntimeEventNotification{
		Event: event,
	})
}

func runtimeEventToFrame(event protocol.RuntimeEvent) (StreamFrame, bool) {
	notification, err := encodeRuntimeEvent(event)
	if err != nil {
		return StreamFrame{}, false
	}
	return StreamFrame{Notification: notification}, true
}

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
	case protocol.RuntimeEvent:
		return runtimeEventToFrame(typed)
	case protocol.SessionShellOutput:
		notification, err := protocol.NewRPCNotification(NotificationShellOutput, typed)
		return StreamFrame{Notification: notification}, err == nil
	case protocol.PluginStreamEvent:
		notification, err := protocol.NewRPCNotification(NotificationPluginStream, typed)
		return StreamFrame{Notification: notification}, err == nil
	default:
		return StreamFrame{}, false
	}
}
