import { existsSync, unlinkSync, writeFileSync } from "node:fs";
import { ClientRequest } from "node:http";
import { join } from "node:path";

const weeklyCaptureDays = 7;
const cancelCapture = join(process.env.PLUGIN_DATA!, "cancel-before-publication");
const end = ClientRequest.prototype.end;
ClientRequest.prototype.end = function (
  this: ClientRequest,
  chunk: unknown,
  ...args: unknown[]
) {
  const query =
    typeof chunk === "string"
      ? (JSON.parse(chunk) as { method?: string; params?: { sinceDays?: number } })
      : undefined;
  if (query?.method === "usage.summary") {
    // The capture can resume only after this response event returns.
    this.once("response", (response) => {
      const marker = join(process.env.PLUGIN_DATA!, "capture-interrupted");
      if (existsSync(marker)) return;
      writeFileSync(marker, "observed-before-publication");
      if (existsSync(cancelCapture)) return;
      if (query.params?.sinceDays === weeklyCaptureDays) {
        response.destroy();
        return;
      }
      process.exit(0);
    });
  }
  return Reflect.apply(end, this, [chunk, ...args]);
} as typeof end;

const { Archive } = await import("../../../../plugins/usagereports/backend/archive");
const capture = Archive.prototype.capture;
Archive.prototype.capture = function (context, read) {
  if (!existsSync(cancelCapture)) return capture.call(this, context, read);
  const controller = new AbortController();
  const signal = AbortSignal.any([context.signal, controller.signal]);
  return capture.call(this, { ...context, signal }, async (days) => {
    const accounting = await read(days);
    unlinkSync(cancelCapture);
    controller.abort();
    return accounting;
  });
};

const { default: backend } =
  await import("../../../../plugins/usagereports/backend/start");
export default backend;
