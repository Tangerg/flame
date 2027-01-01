import { useEffectEvent, useLayoutEffect, useRef } from "react";
import { useContentVisible } from "../content-visibility";

interface OpenChange {
  readonly isCanceled: boolean;
  cancel(): void;
}

interface PopupConnection {
  phase: "active" | "retiring" | "retired";
}

/** Ends a connection, also when the owner of the popup fails to close it. */
function retire(connection: PopupConnection, close: () => void) {
  connection.phase = "retiring";
  try {
    close();
  } finally {
    connection.phase = "retired";
  }
}

export function useHiddenRootRetirement<
  Actions extends { close(): void },
  Details extends OpenChange = OpenChange,
>({
  open,
  onOpenChange,
}: {
  open?: boolean;
  onOpenChange?(open: boolean, details: Details): void;
}) {
  const visible = useContentVisible();
  const actionsRef = useRef<Actions | null>(null);
  const connection = useRef<PopupConnection>({ phase: "active" });
  const openIntent = useRef({ open: open ?? false });
  useLayoutEffect(() => {
    if (open !== undefined) openIntent.current = { open };
  }, [open]);
  const disconnect = useEffectEvent((scope: PopupConnection) =>
    retire(scope, () => {
      if (openIntent.current.open) actionsRef.current?.close();
    }),
  );
  useLayoutEffect(() => {
    if (!visible) return;
    const scope: PopupConnection = { phase: "active" };
    connection.current = scope;
    return () => disconnect(scope);
  }, [visible]);
  // Controlled props can introduce another open intent while the owner remains hidden.
  const retireHidden = useEffectEvent(() => {
    if (!visible) disconnect(connection.current);
  });
  useLayoutEffect(() => retireHidden(), [open]);
  return {
    actionsRef,
    onOpenChange(next: boolean, details: Details) {
      const scope = connection.current;
      if (
        scope.phase === "retired" ||
        (next && (!visible || scope.phase !== "active"))
      ) {
        details.cancel();
        return;
      }
      // The callback can synchronously unmount the root or commit a newer intent.
      const previous = openIntent.current;
      const change = { open: next ? previous.open : false };
      openIntent.current = change;
      onOpenChange?.(next, details);
      // A reconnect creates a new connection; this opening still belongs to the retired one.
      if (next && scope.phase !== "active") details.cancel();
      if (openIntent.current === change) {
        openIntent.current = details.isCanceled ? previous : { open: next };
      }
    },
  };
}

export function useHiddenPopupRelease() {
  const visible = useContentVisible();
  const portalRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const portal = portalRef.current;
    if (visible || !portal) return;
    const active = portal.ownerDocument.activeElement;
    if (active instanceof HTMLElement && portal.contains(active)) active.blur();
  }, [visible]);
  return { visible, portalRef };
}
