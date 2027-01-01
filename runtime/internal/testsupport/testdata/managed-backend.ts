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
    "CREATE TABLE records(name TEXT PRIMARY KEY)",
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
  handlers.implement(
    contract.portable.method("fixture.record"),
    (value) => value as string,
    async (context, name) => {
      const record = { name, saved: 0 };
      const save = (): unknown => {
        db.prepare("INSERT INTO records VALUES (?)").run(name);
        record.saved = Number(
          db.prepare("SELECT count(*) AS n FROM records").get()!.n,
        );
        if (name === "missing") return undefined;
        if (name === "wrong") return { name };
        return record;
      };
      let answer: unknown;
      switch (name) {
        case "external":
          answer = await commands.perform(context, async (admit) => {
            admit();
            return save();
          });
          break;
        case "prepared":
          answer = await commands.invokeAfter(context, async () => name, save);
          break;
        default:
          answer = commands.invoke(context, save);
      }
      // The backend can still change its working copy after committing.
      record.name = "changed after commit";
      return answer;
    },
  );
  handlers.queryTool(
    {
      name: "usage_query",
      title: "Read the workspace",
      description: "Read the calling workspace without a command.",
      inputSchema: { type: "object", additionalProperties: false },
    },
    (context) => {
      if (
        context.command ||
        !context.execution?.workspace ||
        context.invocation?.origin !== "model"
      ) {
        throw new Error("fixture: expected a read-only tool invocation");
      }
      return {
        output: { content: [{ kind: "text", text: "query-without-command" }] },
      };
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
