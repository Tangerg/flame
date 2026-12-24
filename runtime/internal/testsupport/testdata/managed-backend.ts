import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import {
  Backend,
  Capability,
  canonicalJSON,
  originalCommand,
  parseJSON,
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
const backend = new Backend({ name: "managed" });
backend.contribute("probe", contract);
let runtime: RuntimeClient | undefined;
backend.onSetup((context) => {
  runtime = context.runtime;
});
function host(): RuntimeClient {
  if (!runtime) throw new Error("fixture: the Runtime import is required");
  return runtime;
}
backend.implement(
  contract.portable.method("fixture.usage"),
  (value) => value as { from: string },
  (context, input) => {
    if (context.command)
      throw new Error("fixture: a query cannot be settled as a command");
    return host()["usage.report"]!(input, {
      signal: context.signal,
      invocation: context.invocation,
    });
  },
);
// This fixture retains nothing, so a lost answer leaves the call unknown.
backend.toolReceipts(() => ({}));
backend.commandTool(
  {
    name: "usage_probe",
    title: "Read usage details",
    description: "Read the calling Runtime accounting evidence.",
    inputSchema: { type: "object", additionalProperties: false },
  },
  async (context) => {
    if (
      context.invocation?.origin !== "model" ||
      context.invocation.target.scope !== "installation" ||
      !context.invocation.parent
    )
      throw new Error("fixture: original tool invocation is required");
    const command = originalCommand(context);
    if (
      !command.id ||
      command.kind !== "tool" ||
      command.method !== "usage_probe" ||
      command.input !== "{}" ||
      command.inputDigest !== createHash("sha256").update("{}").digest("hex")
    )
      throw new Error("fixture: cannot retain the original tool request");
    const call = { signal: context.signal, invocation: context.invocation };
    const discovery = (await host()["runtime.describe"]!({}, call)) as {
      instanceId: string;
    };
    const summary = await host()["usage.report"]!({}, call);
    return {
      output: {
        content: [
          {
            kind: "text",
            text:
              "captured-tool-owner:" +
              discovery.instanceId +
              ":" +
              context.invocation.id +
              ":" +
              context.invocation.target.reference +
              ":" +
              canonicalJSON(summary),
          },
        ],
      },
    };
  },
);
export default backend;
