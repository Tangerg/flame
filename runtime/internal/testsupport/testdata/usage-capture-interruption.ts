import { existsSync, readFileSync, unlinkSync } from "node:fs";
import { join } from "node:path";
import { dataDirectory, type CallContext } from "@flame/backend-sdk";
import { Commands } from "@flame/backend-sdk/sqlite";

type InvokeAfter = (
  this: Commands,
  context: CallContext,
  work: () => Promise<unknown>,
  apply: (done: unknown) => unknown,
) => Promise<unknown>;

const marker = join(dataDirectory(), "interrupt-capture");
const original = Commands.prototype.invokeAfter as InvokeAfter;

// Cuts one capture off after it has read the usage and before it saves it.
const interrupted: InvokeAfter = function (context, work, apply) {
  if (!existsSync(marker)) return original.call(this, context, work, apply);
  const cut = readFileSync(marker, "utf8");
  unlinkSync(marker);
  const canceled = new AbortController();
  const signal = AbortSignal.any([context.signal, canceled.signal]);
  return original.call(
    this,
    { ...context, signal },
    async () => {
      const done = await work();
      if (cut === "exit") process.exit(0);
      if (cut === "fail") throw new Error("the fixture lost what it read");
      if (cut !== "cancel") throw new Error("unexpected cut");
      canceled.abort();
      return done;
    },
    apply,
  );
};
Commands.prototype.invokeAfter = interrupted as Commands["invokeAfter"];

const { default: backend } =
  await import("../../../../plugins/usagereports/backend/start");
export default backend;
