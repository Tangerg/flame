import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Commands, Database } from "@flame/backend-sdk/sqlite";
import {
  Backend,
  Capability,
  canonicalJSON,
  dataDirectory,
  originalCommand,
  parseJSON,
  type CallContext,
  type RuntimeClient,
} from "@flame/backend-sdk";

console.info("managed conformance initialized");
const contract = new Capability(
  parseJSON(
    readFileSync(
      new URL("./io.github.tangerg.flame/contract.json", import.meta.url),
      "utf8",
    ),
  ),
);
const backend = new Backend();
backend.contribute("probe", contract);
backend.onSetup(({ runtime, lifetime }, handlers) => {
  if (!runtime) throw new Error("fixture: the Runtime import is required");
  const db = Database.open(join(dataDirectory(), "probe.db"), [
    Commands.schema,
  ]);
  lifetime.cleanup(() => db.close(), "probe receipts");
  const commands = new Commands(db);

  handlers.implement(
    contract.portable.method("fixture.usage"),
    (value) => value as { from: string },
    (context, input) => {
      if (context.command) {
        throw new Error("fixture: a query cannot be settled as a command");
      }
      return runtime["usage.report"]!(input, {
        signal: context.signal,
        invocation: context.invocation,
      });
    },
  );
  handlers.commandTool(
    {
      name: "usage_probe",
      title: "Read usage details",
      description: "Read the calling Runtime accounting evidence.",
      inputSchema: { type: "object", additionalProperties: false },
    },
    {
      execute: (context) =>
        commands.invokeAfter(
          context,
          () => capturedOwner(context, runtime),
          (text) => text,
        ),
      result: (text) => ({ output: { content: [{ kind: "text", text }] } }),
    },
  );
  return commands;
});
export default backend;

async function capturedOwner(
  context: CallContext,
  runtime: RuntimeClient,
): Promise<string> {
  if (
    context.invocation?.origin !== "model" ||
    context.invocation.target.scope !== "installation" ||
    !context.invocation.parent
  ) {
    throw new Error("fixture: original tool invocation is required");
  }
  const command = originalCommand(context);
  if (
    !command.id ||
    command.method !== "usage_probe" ||
    command.input !== "{}" ||
    command.inputDigest !== createHash("sha256").update("{}").digest("hex")
  ) {
    throw new Error("fixture: cannot retain the original tool request");
  }
  const call = { signal: context.signal, invocation: context.invocation };
  const discovery = (await runtime["runtime.describe"]!({}, call)) as {
    instanceId: string;
  };
  const summary = await runtime["usage.report"]!({}, call);
  return (
    "captured-tool-owner:" +
    discovery.instanceId +
    ":" +
    context.invocation.id +
    ":" +
    context.invocation.target.reference +
    ":" +
    canonicalJSON(summary)
  );
}
