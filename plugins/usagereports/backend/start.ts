import { readFileSync } from "node:fs";
import { join } from "node:path";
import {
  Backend,
  Capability,
  dataDirectory,
  originalCommand,
  packageDirectory,
  parseJSON,
  type CallContext,
  type RuntimeClient,
} from "@flame/backend-sdk";
import type { MethodInputs } from "../component/methods.generated";
import { METHODS } from "../contracts/methods";
import { Archive, type Report } from "./archive";

type Period = MethodInputs[typeof METHODS.capture]["period"];

const DAYS: Record<Period, number> = { daily: 1, weekly: 7 };

const contract = new Capability(
  parseJSON(
    readFileSync(
      join(
        packageDirectory(),
        "io.github.tangerg.flame/contracts/capability.generated.json",
      ),
      "utf8",
    ),
  ),
);
const backend = new Backend();
backend.contribute("usage-reports", contract);
let archive: Archive;
let runtime: RuntimeClient | undefined;
backend.onSetup((context) => {
  archive = new Archive(join(dataDirectory(), "reports.db"), contract);
  context.defer(() => archive.close());
  runtime = context.runtime;
  return archive.commands;
});

function readUsage(
  { signal, invocation }: CallContext,
  period: Period,
): Promise<Report["summary"]> {
  if (!runtime)
    throw new Error("usage reports: Runtime accounting is unavailable");
  const until = new Date();
  const from = new Date(until.getTime() - DAYS[period] * 86_400_000);
  return runtime["usage.report"]!(
    { from: from.toISOString(), until: until.toISOString(), groupBy: ["day"] },
    { signal, invocation },
  ) as Promise<Report["summary"]>;
}

backend.implement(
  contract.portable.method(METHODS.capture),
  (value) => value as MethodInputs[typeof METHODS.capture],
  (context, { period }) =>
    archive.commands.invokeAfter(
      context,
      () => readUsage(context, period),
      (summary) =>
        archive.add({
          id: originalCommand(context).id,
          period,
          observedAt: summary.observedAt,
          since: summary.from,
          summary,
        }),
    ),
);
backend.implement(
  contract.portable.method(METHODS.list),
  (value) => value,
  () => ({ reports: archive.list() }),
);
backend.implement(
  contract.portable.method(METHODS.get),
  (value) => value as MethodInputs[typeof METHODS.get],
  (_context, { id }) => archive.read(id),
);
backend.implement(
  contract.portable.method(METHODS.delete),
  (value) => value as MethodInputs[typeof METHODS.delete],
  (context, { id }) =>
    archive.commands.invoke(context, () => archive.remove(id)),
);
export default backend;
