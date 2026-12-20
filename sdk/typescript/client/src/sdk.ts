import { createRpcClient } from "./client";
import { createMethods, type Methods } from "./methods";
import type { Transport } from "./transport";
import {
  createMutationJournal,
  type MutationJournalCleanupObserver,
  type MutationJournalStorage,
} from "./mutationJournal";
import { RpcProtocolError } from "./errors";
import type { ServerCapabilities, AcquireComponentRequest } from "@flame/runtime-client/wire";
import { requireCapabilities } from "./preflight";
import { createWireCallPath, type WireCallPath } from "./wireCallPath";

export interface FlameClient extends Methods {
  readonly content: Transport["content"];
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
  const rpc = createRpcClient(transport, () => capabilities?.()?.scope, commandWaitMs);
  const wire = createWireCallPath(rpc, { capabilities, mutationJournal });
  let closePromise: Promise<void> | undefined;
  const close = (): Promise<void> => {
    if (!closePromise) {
      mutationJournal.dispose();
      closePromise = rpc.close();
    }
    return closePromise;
  };
  return Object.assign(createMethods(wire, mutationJournal), {
    close,
    content: transport.content,
    queryJSON: wire.queryJSON,
  });
}

// A grant inherits the Runtime store, never the host's command scope.
// Verify its exact source before exposing methods or opening its journal.
export async function connectComponentClient(
  transport: Transport,
  host: ServerCapabilities,
  component: Pick<AcquireComponentRequest, "installationId" | "release" | "componentId">,
  options: { mutationStorage?: MutationJournalStorage; signal?: AbortSignal } = {},
): Promise<FlameClient> {
  let capabilities: ServerCapabilities | undefined;
  const client = createFlameClient(transport, {
    capabilities: () => capabilities,
    mutationStorage: options.mutationStorage,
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
      actor.id !== component.componentId ||
      source?.installationId !== component.installationId ||
      source.release !== component.release ||
      source.contributionId !== component.componentId
    ) {
      throw new RpcProtocolError("runtime.describe", [
        {
          path: "actor",
          detail: "the delegated use does not belong to the acquired component and store",
        },
      ]);
    }
    capabilities = discovery;
    return client;
  } catch (error) {
    await client.close();
    throw error;
  }
}

// A component receives only the delegated transport. Opening control
// domains, managing installations and closing the connection stay private.
export function componentRuntime(client: FlameClient) {
  const { plugins, runtime, host, bindings } = client;
  return Object.freeze({
    runtime: Object.freeze({ describe: runtime.describe, watch: runtime.watch }),
    host: Object.freeze({ executables: host.executables }),
    bindings: Object.freeze({ resolve: bindings.resolve, point: bindings.point }),
    plugins: Object.freeze({
      commands: plugins.commands,
      commandsVersion: plugins.commandsVersion,
      subscribeCommands: plugins.subscribeCommands,
      observeRecovery: plugins.observeRecovery,
      queryStream: plugins.queryStream,
      stream: plugins.stream,
      command: plugins.command,
      contract: plugins.contract,
      call: plugins.call,
      invoke: plugins.invoke,
      asset: plugins.asset,
      readLocale: plugins.readLocale,
    }),
    content: client.content,
    sessions: client.sessions,
    history: client.history,
    projects: client.projects,
    trajectory: client.trajectory,
    changes: client.changes,
    invocations: client.invocations,
    runs: Object.freeze({ get: client.runs.get, list: client.runs.list }),
    plans: client.plans,
    requests: client.requests,
    tools: client.tools,
    items: client.items,
    workspaces: client.workspaces,
    files: client.files,
    tasks: client.tasks,
    hooks: client.hooks,
    guidance: client.guidance,
    skills: client.skills,
    mcp: client.mcp,
    rules: client.rules,
    providers: client.providers,
    models: client.models,
    usage: client.usage,
    goals: client.goals,
    feedback: client.feedback,
  });
}
export type ComponentRuntime = ReturnType<typeof componentRuntime>;
