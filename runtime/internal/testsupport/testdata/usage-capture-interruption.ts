import { existsSync, readFileSync, unlinkSync } from "node:fs";
import { join } from "node:path";
import { Archive } from "../../../../plugins/usagereports/backend/archive";

const marker = join(process.env.PLUGIN_DATA!, "interrupt-capture");
const capture = Archive.prototype.capture;
Archive.prototype.capture = function (context, input, read) {
  if (!existsSync(marker)) return capture.call(this, context, input, read);
  const controller = new AbortController();
  const signal = AbortSignal.any([context.signal, controller.signal]);
  return capture.call(this, { ...context, signal }, input, async (days) => {
    const cut = readFileSync(marker, "utf8");
    unlinkSync(marker);
    // Exercise the real Runtime import with a rejected accounting period.
    if (cut === "reject") return read(0);
    const accounting = await read(days);
    if (cut === "exit") process.exit(0);
    if (cut !== "cancel") throw new Error("unexpected accounting cutpoint");
    controller.abort();
    return accounting;
  });
};

const { default: backend } =
  await import("../../../../plugins/usagereports/backend/start");
export default backend;
