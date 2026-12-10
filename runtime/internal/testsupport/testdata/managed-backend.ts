import { readFileSync } from "node:fs";
import {
  Backend,
  Capability,
  canonicalJSON,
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
  (value) => value as { sinceDays: number },
  (context, input) =>
    host()["usage.summary"]!(input, {
      signal: context.signal,
      invocation: context.invocation,
    }),
);
backend.tool(
  {
    name: "usage_probe",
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
    const summary = await host()["usage.summary"]!(
      {},
      { signal: context.signal, invocation: context.invocation },
    );
    return {
      output: {
        content: [
          {
            kind: "text",
            text:
              "captured-tool-owner:" +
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
