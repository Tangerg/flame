import { callDesktop, DesktopError } from "@/platform/desktopCall";
import { errorMessage, normalizeRuntimeEndpoint } from "@flame/runtime-client";
import { type ClientBootstrap, type ClientHost } from "@/platform/host";
import {
  MAXIMUM_EXPORT_CHUNK_BYTES,
  NotificationOpenedEvent,
  NotificationTargetSchema,
  ViewLinkAvailableEvent,
  WindowExitRequestedEvent,
  WindowExitRequestSchema,
} from "@/platform/desktop.generated";
import { createBrowserPreview } from "@/platform/browserPreview";

interface DesktopHostBinding {
  call(method: string, ...args: unknown[]): Promise<unknown>;
  on(event: string, listener: (data: unknown) => void): Promise<() => void>;
}

async function saveExport(
  binding: DesktopHostBinding,
  filename: string,
  bytes: Uint8Array,
): Promise<"saved" | "canceled"> {
  // The picker yields. A plugin may reuse its buffer as soon as saveFile returns the promise.
  const snapshot = new Uint8Array(bytes);
  const transfer = await callDesktop(binding, "BeginFileSave", filename, snapshot.byteLength);
  if (!transfer) return "canceled";
  try {
    for (let offset = 0; offset < snapshot.byteLength; offset += MAXIMUM_EXPORT_CHUNK_BYTES) {
      const encoded = snapshot.subarray(offset, offset + MAXIMUM_EXPORT_CHUNK_BYTES).toBase64();
      await callDesktop(binding, "AppendFileSave", transfer, offset, encoded);
    }
    await callDesktop(binding, "FinishFileSave", transfer);
    return "saved";
  } catch (error) {
    try {
      await callDesktop(binding, "CancelFileSave", transfer);
    } catch (cleanup) {
      if (!(cleanup instanceof DesktopError && cleanup.code === "save_missing")) {
        throw new DesktopError(
          error instanceof DesktopError ? error.code : "host_failed",
          `file export failed: ${errorMessage(error)}, cleanup failed: ${errorMessage(cleanup)}`,
          { cause: new AggregateError([error, cleanup]) },
        );
      }
    }
    throw error;
  }
}
export function createDesktopHostClient(binding: DesktopHostBinding): ClientHost {
  let pending: Promise<ClientBootstrap> | undefined;
  return {
    kind: "desktop",
    openBrowserPreview: createBrowserPreview(binding),
    bootstrap() {
      pending ??= (async () => {
        const { localRuntime } = await callDesktop(binding, "Bootstrap");
        const endpoint = normalizeRuntimeEndpoint(localRuntime.endpoint);
        if (!endpoint) {
          throw new DesktopError(
            "runtime_unavailable",
            "desktop host returned an invalid runtime endpoint",
          );
        }
        return {
          runtime: { ...localRuntime, endpoint },
          localFilesystemEndpoint: endpoint,
        };
      })().finally(() => {
        pending = undefined;
      });
      return pending;
    },
    async chooseWorkingDirectory() {
      const selection = await callDesktop(binding, "ChooseWorkingDirectory");
      return selection || null;
    },
    saveFile({ filename, bytes }) {
      return saveExport(binding, filename, bytes);
    },
    async revealPath(path) {
      await callDesktop(binding, "RevealPath", path);
      return true;
    },
    async openPath(path) {
      await callDesktop(binding, "OpenPath", path);
      return true;
    },
    openTerminal(directory) {
      return callDesktop(binding, "OpenTerminal", directory);
    },
    notificationAuthorization() {
      return callDesktop(binding, "NotificationAuthorization");
    },
    requestNotificationAuthorization() {
      return callDesktop(binding, "RequestNotificationAuthorization");
    },
    async sendNotification(notification) {
      await callDesktop(binding, "SendNotification", notification);
      return true;
    },
    async onNotificationOpened(listener) {
      return binding.on(NotificationOpenedEvent, (data) => {
        const target = NotificationTargetSchema.safeParse(data);
        if (target.success) listener(target.data);
        else console.error("[desktop] notification opened without a target:", data);
      });
    },
    async guardWindowExit(listener) {
      const stop = await binding.on(WindowExitRequestedEvent, (data) => {
        const { id } = WindowExitRequestSchema.parse(data);
        listener(() => callDesktop(binding, "ContinueWindowExit", id));
      });
      try {
        await callDesktop(binding, "GuardWindowExit");
        return stop;
      } catch (error) {
        stop();
        throw error;
      }
    },
    async onReferenceLink(listener) {
      let retired = false;
      let pending = Promise.resolve();
      const collect = () => {
        pending = pending
          .then(async () => {
            if (retired) return;
            const { url } = await callDesktop(binding, "TakeViewLink");
            const parsed = url ? URL.parse(url) : null;
            if (parsed && !retired) listener(parsed);
          })
          .catch((error: unknown) => console.error("[desktop] view link read failed:", error));
      };
      const stop = await binding.on(ViewLinkAvailableEvent, collect);
      collect();
      return () => {
        retired = true;
        stop();
      };
    },
    revealWindow() {
      return callDesktop(binding, "RevealWindow");
    },
    async windowChrome() {
      const { measured, controlsCentreY, controlsInlineEnd } = await callDesktop(
        binding,
        "WindowChrome",
      );
      return measured ? { controlsCentreY, controlsInlineEnd } : null;
    },
  };
}
