import { receiptDatabase } from "@flame/backend-sdk/sqlite";
import { METHODS } from "../contracts/methods";
import { readFileSync } from "node:fs";
import { isAbsolute, join } from "node:path";
import {
  Backend,
  Capability,
  parseJSON,
  type RuntimeClient,
} from "@flame/backend-sdk";
import { Archive, type Capture } from "./archive";

const root = process.env.PLUGIN_ROOT;
const data = process.env.PLUGIN_DATA;
if (!root || !isAbsolute(root) || !data || !isAbsolute(data))
  throw new Error(
    "usage reports: absolute plugin resource and data directories are required",
  );
const contract = new Capability(
  parseJSON(
    readFileSync(
      join(root, "io.github.tangerg.flame/contracts/capability.generated.json"),
      "utf8",
    ),
  ),
);
const backend = new Backend({ name: "usagereports" });
backend.contribute("usage-reports", contract);
let archive: Archive;
let runtime: RuntimeClient | undefined;
backend.onSetup((context) => {
  archive = new Archive(receiptDatabase(process.env), contract);
  context.defer(() => archive.close());
  runtime = context.runtime;
});
backend.implement(
  contract.portable.method(METHODS.capture),
  (value) => value as Capture,
  (context, input) =>
    archive.capture(context, input, async (days) => {
      if (!runtime)
        throw new Error("usage reports: Runtime accounting is unavailable");
      const until = new Date();
      const from = new Date(until.getTime() - days * 86_400_000);
      return runtime["usage.report"]!(
        {
          from: from.toISOString(),
          until: until.toISOString(),
          groupBy: ["day"],
        },
        { signal: context.signal, invocation: context.invocation },
      );
    }),
);
backend.implement(
  contract.portable.method(METHODS.list),
  (value) => value,
  () => ({ reports: archive.list() }),
);
backend.implement(
  contract.portable.method(METHODS.get),
  (value) => value as { id: string },
  (_context, input) => archive.read(input.id),
);
backend.implement(
  contract.portable.method(METHODS.delete),
  (value) => value as { id: string },
  (context, input) => archive.remove(context, input),
);
backend.receipts((request) => archive.receipt(request));
export default backend;
