import { existsSync, writeFileSync } from "node:fs";
import { ClientRequest } from "node:http";
import { join } from "node:path";

const weeklyCaptureDays = 7;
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
      if (query.params?.sinceDays === weeklyCaptureDays) {
        response.destroy();
        return;
      }
      process.exit(0);
    });
  }
  return Reflect.apply(end, this, [chunk, ...args]);
} as typeof end;

const { default: backend } =
  await import("../../../../plugins/usagereports/backend/start");
export default backend;
