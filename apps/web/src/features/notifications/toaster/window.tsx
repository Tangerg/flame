import { ClipboardReceiptProvider, ToastProvider, useToast } from "@flame/ui";
import { t } from "@/lib/i18n/index";
import { useLayoutEffect, useState, type ReactNode } from "react";
import { NotificationFeed } from "@/features/notifications/public/notifications";

type StartWindow = (messages: NotificationFeed, render: (content: ReactNode) => void) => () => void;

export function WindowNotifications({ start }: { start: StartWindow }) {
  return (
    <ToastProvider>
      <NotificationRoot start={start} />
    </ToastProvider>
  );
}

function NotificationRoot({ start }: { start: StartWindow }) {
  const toast = useToast();
  const [content, render] = useState<ReactNode>(null);
  useLayoutEffect(() => {
    const messages = new NotificationFeed((message) => {
      toast({
        title: message.message,
        description: message.description,
        type: message.level,
        persistent: message.lifetime === "persistent",
        action: message.action,
      });
    });
    let stop: () => void;
    try {
      stop = start(messages, render);
    } catch (error) {
      messages.dispose();
      throw error;
    }
    return () => {
      messages.dispose();
      stop();
    };
  }, [toast, start]);
  return (
    <ClipboardReceiptProvider
      onReceipt={(receipt) =>
        toast({
          id: receipt.id,
          type: receipt.status === "copied" ? "success" : "error",
          title: t(receipt.status === "copied" ? "common.copied" : "common.copyFailed"),
          description: receipt.label,
        })
      }
    >
      {content}
    </ClipboardReceiptProvider>
  );
}
