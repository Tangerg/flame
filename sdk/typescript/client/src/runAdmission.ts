import type { WireParams } from "@flame/runtime-client/methods";
import type {
  CommandLookup,
  Receipt,
  SessionKey,
  Started,
  Delivery,
  Responded,
} from "@flame/runtime-client/wire";
import { OperationFailure, protocolViolation } from "./errors";
import { MutationLookupError } from "./mutation";
import type { RunCommand } from "./mutationJournalEntry";

type Method = `runs.${RunCommand["operation"]}`;

/** A verified command can outlive the history in which its Run was admitted. */
export interface RunAdmission extends Readonly<SessionKey> {
  readonly status: "accepted" | "retired";
  readonly runId: string;
  readonly userItemId?: string;
}

export class RunHistoryRemovedError extends OperationFailure {
  override readonly name = "RunHistoryRemovedError";

  constructor(
    readonly admission: RunAdmission,
    receipt: Receipt,
  ) {
    super(
      "result_unavailable",
      "The run command was accepted but its history has been removed.",
      undefined,
      receipt,
    );
  }
}

function mismatch(path: string): never {
  throw protocolViolation("commands.get", path, "does not prove the original run command");
}

export function readRunAdmission(
  params: WireParams<Method | "runs.cancel">,
  result: CommandLookup,
): { receipt: Receipt; admission: RunAdmission } {
  const { receipt, decision } = result;
  if (!receipt) mismatch("receipt");
  const retired = result.body?.state === "expired" && result.outcome === "done";
  if (!retired && !decision) throw MutationLookupError.observed(result);
  const ref = (type: string) => {
    const refs = receipt.refs.filter((entry) => entry.type === type);
    if (refs.length > 1) mismatch("receipt.refs");
    return refs[0]?.id;
  };
  const sessionId = ref("Session");
  const historyId = ref("History");
  const runId = ref("Run");
  const itemId = ref("Item");
  if (!sessionId || !historyId || !runId) mismatch("receipt.refs");
  if ("target" in params) {
    if (
      params.target.kind === "existing" &&
      (params.target.sessionId !== sessionId || params.target.historyId !== historyId)
    ) {
      mismatch("receipt.refs");
    }
    if (!itemId) mismatch("receipt.refs");
  } else if (params.sessionId !== sessionId || params.historyId !== historyId) {
    mismatch("receipt.refs");
  } else if ("runId" in params) {
    if (runId !== params.runId || itemId) {
      mismatch("receipt.refs");
    }
  } else if (runId !== params.rootRunId || Boolean(itemId) !== Boolean(params.input?.length)) {
    mismatch("receipt.refs");
  }
  return {
    receipt,
    admission: {
      status: retired ? "retired" : "accepted",
      sessionId,
      historyId,
      runId,
      userItemId: itemId,
    },
  };
}

export function checkRunDelivery(
  method: Method,
  params: WireParams<Method>,
  admission: RunAdmission,
  value: Started | Responded | Delivery,
) {
  const { sessionId, runId, userItemId: itemId } = admission;
  if ("target" in params) {
    if (
      !("runId" in value) ||
      value.sessionId !== sessionId ||
      value.runId !== runId ||
      value.userItemId !== itemId ||
      value.historyId !== admission.historyId
    ) {
      mismatch("decision.value");
    }
  }
  if ("resolutions" in value && value.rootRunId !== runId) mismatch("decision.value.rootRunId");
  const delivery = "origin" in value ? value : value.delivery;
  const expectedOrigin =
    method === "runs.start" ? "opening" : method === "runs.respond" ? "response" : "steer";
  if (
    delivery?.userItemId !== itemId ||
    (delivery && (delivery.rootRunId !== runId || delivery.origin !== expectedOrigin))
  ) {
    mismatch("decision.value.delivery");
  }
}
