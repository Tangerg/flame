import { useNotifications } from "@/features/notifications/public/notifier";
import { useCallback, useRef, useState } from "react";
import { useT } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import type { NotifySource } from "@/features/notifications/public/notifications";
interface CommandActionConfig {
  wasRetired?: (error: unknown) => boolean;
  fallback: string;
  source?: NotifySource;
  onError?: (message: string, error: unknown) => void;
}

interface CommandAction {
  busy: boolean;
  run: (command: () => Promise<unknown>) => void;
}

export function useCommandAction({
  wasRetired,
  fallback,
  source,
  onError,
}: CommandActionConfig): CommandAction {
  const t = useT();
  const { messages } = useNotifications();
  const inFlight = useRef(false);
  const [busy, setBusy] = useState(false);

  const run = useCallback(
    (command: () => Promise<unknown>) => {
      if (inFlight.current) return;
      inFlight.current = true;
      setBusy(true);
      command()
        .catch((error: unknown) => {
          if (wasRetired?.(error)) return;
          const message = rpcErrorText(t, error) ?? fallback;
          if (onError) {
            onError(message, error);
          } else {
            messages.notify("error", message, source ? { source } : undefined);
          }
        })
        .finally(() => {
          inFlight.current = false;
          setBusy(false);
        });
    },
    [t, fallback, onError, source, wasRetired, messages],
  );

  return { busy, run };
}
