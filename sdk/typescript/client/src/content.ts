import { inspectCommand, decisionValue } from "./commandResult";
import { MutationLookupError, mutationSettlementIsUnknown, refusalRegistration } from "./mutation";
import type { DispatchPhase } from "./durableMutationJournal";
import type { MutationJournal } from "./mutationJournal";
import type { Transport, ContentUpload } from "./transport";
import type { RpcClient } from "./client";
import type { WireCallPath } from "./wireCallPath";
import { contentDigest, verifyUpload } from "./request";
import { OperationFailure, RpcProtocolError, RpcTransportError } from "./errors";
import { validateWire } from "./generated/wire.validate.generated";
import type { Content, ContentDecision } from "@flame/runtime-client/wire";

/**
 * Bytes are supplied afresh, never written into a command journal. The exact
 * digest and metadata select an outstanding staging operation in this scope.
 */
export function contentClient(
  content: Transport["content"],
  journal: MutationJournal,
  wire: WireCallPath,
  requestScope: RpcClient["requestScope"],
) {
  return {
    async read(source: Content, signal?: AbortSignal) {
      return content.read({ ...source }, signal, await requestScope(signal));
    },
    pending: () => journal.pendingUploads(),
    async stage(upload: ContentUpload, signal?: AbortSignal): Promise<ContentDecision> {
      signal?.throwIfAborted();
      const { purpose, mediaType, name } = upload;
      const data = new Uint8Array(upload.data);
      const digest = await contentDigest(data);
      signal?.throwIfAborted();
      const metadata = { purpose, mediaType, ...(name !== undefined ? { name } : {}) };
      const original = journal.reserve({
        method: "content.stage",
        params: { ...metadata, digest },
      });
      return original.run(async (attempt) => {
        const { namespace, idempotencyKey: key, signal, needsLookup } = attempt;
        const prepared = { ...metadata, data, key, sha256: digest, scope: namespace };
        if (needsLookup) {
          const lookup = await inspectCommand(
            wire.callDirect,
            "content.stage",
            key,
            namespace,
            signal,
          );
          if (lookup.state !== "absent") {
            if (lookup.body?.state === "expired") {
              throw new OperationFailure(
                "content_gone",
                "The original upload expired",
                undefined,
                lookup.receipt,
              );
            }
            if (!lookup.decision) throw MutationLookupError.observed(lookup);
            const decision = lookup.decision;
            const value = decisionValue(decision);
            const result = { state: decision.state, receipt: decision.receipt, value };
            const errors = validateWire("ContentDecision", result);
            if (errors.length) throw new RpcProtocolError("Content receipt", errors);
            return verifyUpload(prepared, result as ContentDecision);
          }
        }
        let phase: DispatchPhase | undefined;
        try {
          return await content.stage(prepared, signal, () => {
            phase = attempt.markDispatched();
          });
        } catch (error) {
          if (
            (phase === undefined && !needsLookup) ||
            (error instanceof RpcTransportError &&
              (phase === "initial" || refusalRegistration(error) === true)) ||
            mutationSettlementIsUnknown(error)
          ) {
            throw error;
          }
          throw new MutationLookupError(error);
        }
      }, signal);
    },
  };
}
