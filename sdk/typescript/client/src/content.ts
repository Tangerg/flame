import { inspectCommand, decisionValue } from "./commandResult";
import {
  createMutationPromise,
  MutationLookupError,
  mutationSettlementIsUnknown,
  refusalRegistration,
} from "./mutation";
import type { DispatchPhase } from "./durableMutationJournal";
import type { MutationJournal } from "./mutationJournal";
import type { Transport, ContentUpload } from "./transport";
import type { WireCallPath } from "./wireCallPath";
import { contentDigest, verifyUpload } from "./request";
import { OperationFailure, RpcProtocolError, RpcTransportError } from "./errors";
import { validateWire } from "./generated/wire.validate.generated";
import type { Content, ContentDecision } from "@flame/runtime-client/wire";

// Bytes are supplied afresh, never written into a command journal. The exact
// digest and metadata select an outstanding staging operation in this scope.
export function contentClient(
  content: Transport["content"],
  journal: MutationJournal,
  wire: WireCallPath,
  scope: () => string | undefined,
) {
  return {
    read: (source: Content, signal?: AbortSignal) => content.read(source, signal, scope()),
    pending: () => journal.pendingUploads(),
    async stage(upload: ContentUpload, signal?: AbortSignal): Promise<ContentDecision> {
      signal?.throwIfAborted();
      const { purpose, mediaType, name } = upload;
      const data = new Uint8Array(upload.data);
      const digest = await contentDigest(data);
      signal?.throwIfAborted();
      const metadata = { purpose, mediaType, ...(name !== undefined ? { name } : {}) };
      const original = journal.reserve("content.stage", { ...metadata, digest });
      return original.track(() =>
        createMutationPromise(
          async (key, { signal }) => {
            const { namespace, delivery } = original.lookup();
            const prepared = { ...metadata, data, key, sha256: digest, scope: namespace };
            if (delivery !== "reserved") {
              const lookup = await inspectCommand(
                wire.callDirect,
                "content.stage",
                key,
                namespace,
                signal,
              );
              if (lookup.state !== "absent") {
                if (lookup.body?.state === "expired")
                  throw new OperationFailure(
                    "content_gone",
                    "The original upload expired",
                    undefined,
                    lookup.receipt,
                  );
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
                phase = original.markDispatched();
              });
            } catch (error) {
              if (
                (phase === undefined && delivery === "reserved") ||
                (error instanceof RpcTransportError &&
                  (phase === "initial" || refusalRegistration(error) === true)) ||
                mutationSettlementIsUnknown(error)
              )
                throw error;
              throw new MutationLookupError(error);
            }
          },
          original.idempotencyKey,
          { signal },
        ),
      );
    },
  };
}
