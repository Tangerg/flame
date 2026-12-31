import { componentCommands, componentStorage } from "./componentJournal";
import { componentTransport } from "./componentTransport";
import { contentClient } from "./content";
import { createRpcClient } from "./client";
import { createMethods, type Methods } from "./methods";
import type { Transport } from "./transport";
import {
  createMutationJournal,
  type MutationJournalCleanupObserver,
  type MutationJournalStorage,
} from "./mutationJournal";
import { protocolViolation } from "./errors";
import type { ServerCapabilities, AcquireComponentRequest } from "@flame/runtime-client/wire";
import { requireCapabilities } from "./preflight";
import { createWireCallPath, type WireCallPath } from "./wireCallPath";

export interface FlameClient extends Methods {
  /** Largest page advertised by the current connection, absent before discovery. */
  readonly maximumPageSize: number | undefined;
  readonly content: ReturnType<typeof contentClient>;
  readonly componentCommands: ReturnType<typeof componentCommands>;
  queryJSON: WireCallPath["queryJSON"];
  close(): Promise<void>;
}

export interface FlameClientOptions {
  capabilities?: () => ServerCapabilities | null | undefined;
  mutationStorage?: MutationJournalStorage;
  commandWaitMs?: number;
  onMutationJournalCleanupFailure?: MutationJournalCleanupObserver;
}

export function createFlameClient(
  transport: Transport,
  {
    capabilities,
    mutationStorage,
    onMutationJournalCleanupFailure,
    commandWaitMs,
  }: FlameClientOptions = {},
): FlameClient {
  const mutationJournal = createMutationJournal({
    storage: mutationStorage,
    onCleanupFailure: onMutationJournalCleanupFailure,
    scope: () => {
      const current = capabilities?.();
      return current && { namespace: current.scope, receiptMs: current.limits.receiptMs };
    },
    admitNewCommand: (method, params) => {
      requireCapabilities(method, params, capabilities?.());
    },
  });
  const scope = () => capabilities?.()?.scope;
  const rpc = createRpcClient(transport, scope, commandWaitMs);
  const wire = createWireCallPath(rpc, { capabilities, mutationJournal });
  let closePromise: Promise<void> | undefined;
  const close = (): Promise<void> => {
    if (!closePromise) {
      mutationJournal.dispose();
      closePromise = rpc.close();
    }
    return closePromise;
  };
  const methods = createMethods(wire, mutationJournal);
  return {
    ...methods,
    get maximumPageSize() {
      return capabilities?.()?.limits.pageSize;
    },
    componentCommands: componentCommands(mutationStorage, scope, methods.commands),
    close,
    content: contentClient(transport.content, mutationJournal, wire, rpc.requestScope),
    queryJSON: wire.queryJSON,
  };
}

export type ComponentClient = FlameClient & {
  readonly componentMethods: readonly string[];
};

/**
 * A grant inherits the Runtime store, never the host's command scope.
 * Verify its exact source before exposing methods or opening its journal.
 */
export async function connectComponentClient(
  transport: Transport,
  host: ServerCapabilities,
  component: Pick<AcquireComponentRequest, "installationId" | "release" | "componentId">,
  options: { mutationStorage?: MutationJournalStorage; signal?: AbortSignal } = {},
): Promise<ComponentClient> {
  let capabilities: ServerCapabilities | undefined;
  let contextDigest: string | undefined;
  const client = createFlameClient(componentTransport(transport), {
    capabilities: () => capabilities,
    mutationStorage:
      options.mutationStorage &&
      componentStorage(options.mutationStorage, host.scope, () => {
        if (!contextDigest) throw new Error("The delegated context has not been authenticated");
        return { ...component, contextDigest };
      }),
  });
  try {
    const discovery = await client.runtime.describe(options.signal);
    const { actor, store, scope } = discovery;
    const source = actor.source;
    if (
      scope === host.scope ||
      store.id !== host.store.id ||
      store.generation !== host.store.generation ||
      actor.kind !== "component" ||
      !actor.contextDigest ||
      actor.id !== component.componentId ||
      source?.installationId !== component.installationId ||
      source.release !== component.release ||
      source.contributionId !== component.componentId
    ) {
      throw protocolViolation(
        "runtime.describe",
        "actor",
        "the delegated use does not belong to the acquired component and store",
      );
    }
    contextDigest = actor.contextDigest;
    capabilities = discovery;
    return Object.assign(client, { componentMethods: Object.freeze(discovery.methods) });
  } catch (error) {
    await client.close();
    throw error;
  }
}
