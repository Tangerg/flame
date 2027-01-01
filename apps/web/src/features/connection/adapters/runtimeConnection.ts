import type { ComponentReference } from "@flame/component-sdk";
import type { ClientBootstrap, ClientHost } from "@/platform/host";
import { GenerationRetiredError } from "@/lib/asyncOwnership";
import {
  createRuntimeEndpoint,
  sameRuntimeTarget,
  type RuntimeEndpointTarget,
} from "@/features/connection/application/runtimeEndpoint";
import { bindRuntimeEndpointConfiguration } from "./runtimeEndpointConfiguration";
import { createRuntimeConnectionProjection } from "./runtimeConnectionProjection";
import { runtimeServiceInspector } from "./runtimeServiceInspector";
import type { RuntimeAccess } from "@/features/connection/public/runtime";
import type { RuntimeConnectionGeneration } from "@/features/connection/public/services";

import {
  type FlameClient,
  type BrowserUse,
  type MutationJournalStorage,
  type StreamSocket,
  createHttpTransport,
  createFlameClient,
  connectComponentClient,
  type ComponentClient,
  createSidecarClient,
  createStreamSocket,
} from "@flame/runtime-client";

// Inspection can establish a new store. A client used for commands stays
// pinned to the store that admitted it for the rest of its lifetime.
async function withProbe<T>(
  target: RuntimeEndpointTarget,
  inspect: (client: FlameClient) => Promise<T>,
): Promise<T> {
  const client = createFlameClient(
    createHttpTransport({
      baseUrl: target.endpoint,
      localToken: target.localToken,
      expectedScope: target.expectedScope,
    }),
  );
  try {
    return await inspect(client);
  } finally {
    await client.close();
  }
}

export function createRuntimeConnection(host: ClientHost, storage: MutationJournalStorage) {
  const projection = createRuntimeConnectionProjection();
  let configuration: ReturnType<typeof bindRuntimeEndpointConfiguration> | null = null;
  const endpointListeners = new Set<() => void>();
  const endpointChanged = () => {
    for (const listener of endpointListeners) {
      listener();
    }
  };
  const endpoint = createRuntimeEndpoint(
    {
      read: () => configuration?.read() ?? bootstrap().runtime,
      defaultTarget: () => configuration?.defaultTarget() ?? bootstrap().runtime,
      usesHostCredential: () => configuration?.usesHostCredential() ?? true,
      replace: (target) => {
        assertOpen();
        if (!configuration) throw new Error("Runtime endpoint is not ready");
        return configuration.replace(target);
      },
      reset: () => {
        assertOpen();
        if (!configuration) throw new Error("Runtime endpoint is not ready");
        return configuration.reset();
      },
    },
    (onChange) => {
      endpointListeners.add(onChange);
      return () => endpointListeners.delete(onChange);
    },
    {
      read: () => configuration?.profile(),
      save: (profile, localToken) => {
        assertOpen();
        if (!configuration) throw new Error("Runtime endpoint is not ready");
        return configuration.register(profile, localToken);
      },
      forget: () => configuration?.forget() ?? false,
      async probe(target, signal) {
        const discover = (selected: RuntimeEndpointTarget) =>
          withProbe(selected, async (client) => (await client.runtime.describe(signal)).scope);
        if (target.expectedScope) return discover(target);
        // Verify a scoped request, including browser preflight, before saving a new address.
        const store = await discover(target);
        if (!store) throw new Error("Runtime did not report its store");
        return discover({ ...target, expectedScope: store });
      },
    },
  );
  const access: RuntimeAccess = {
    capabilities: projection.capabilities,
    status: projection.status,
    endpoint,
    connection: projection.stream,
    localWorkspaceAvailable: () => {
      const local = hostBootstrap?.localFilesystemEndpoint;
      return local != null && local.replace(/\/+$/, "") === target().endpoint.replace(/\/+$/, "");
    },
  };
  let shared: {
    target: RuntimeEndpointTarget;
    client: FlameClient;
    streams: StreamSocket;
  } | null = null;
  const retiring = new Set<Promise<void>>();
  const retirementFailures: unknown[] = [];
  let hostBootstrap: ClientBootstrap | null = null;
  let bootstrapLease: object = {};
  let closed = false;
  let disposal: Promise<void> | undefined;
  const assertOpen = () => {
    if (closed) throw new Error("Runtime connection is closed");
  };
  const retire = () => {
    if (!shared) return;
    const { client, streams } = shared;
    shared = null;
    let closing!: Promise<void>;
    closing = client
      .close()
      .catch((error: unknown) => {
        retirementFailures.push(error);
      })
      .finally(() => retiring.delete(closing));
    retiring.add(closing);
    streams.close();
  };
  const bootstrap = (): ClientBootstrap => {
    assertOpen();
    if (!hostBootstrap) throw new Error("client host has not completed bootstrap");
    return hostBootstrap;
  };
  const readHost = async (signal?: AbortSignal) => {
    const lease = (bootstrapLease = {});
    const observation = await host.bootstrap();
    if (closed || lease !== bootstrapLease || signal?.aborted) return false;
    hostBootstrap = observation;
    endpointChanged();
    return true;
  };
  const target = (): RuntimeEndpointTarget => configuration?.read() ?? bootstrap().runtime;
  const retireChanged = (selected: RuntimeEndpointTarget) => {
    if (shared && !sameRuntimeTarget(shared.target, selected)) retire();
  };
  const connectionAt = (selected: RuntimeEndpointTarget) => {
    assertOpen();
    retireChanged(selected);
    if (shared) return shared;
    const { endpoint: baseUrl, localToken, expectedScope } = selected;
    const streams = createStreamSocket(baseUrl);
    const client = createFlameClient(
      createHttpTransport({
        baseUrl,
        localToken,
        expectedScope,
        streams,
      }),
      { capabilities: projection.capabilities.current, mutationStorage: storage },
    );
    shared = { target: { ...selected }, client, streams };
    return shared;
  };
  return {
    client: () => connectionAt(target()).client,
    async openBrowserRealmClient(
      generation: RuntimeConnectionGeneration,
      browser?: BrowserUse,
      source?: ComponentReference,
      signal?: AbortSignal,
    ): Promise<FlameClient | ComponentClient> {
      const selected = target();
      const { endpoint, localToken } = selected;
      const capabilities = projection.capabilities.current();
      if (
        projection.stream.connectionGeneration() !== generation ||
        generation.process.endpoint !== endpoint ||
        !capabilities
      ) {
        throw new GenerationRetiredError("browser_realm");
      }
      const { streams } = connectionAt(selected);
      if (source) {
        if (!browser) throw new TypeError("Component acquisition requires an active browser use");
        const client = await connectComponentClient(
          createHttpTransport({
            baseUrl: endpoint,
            localToken,
            browser,
            streams,
          }),
          capabilities,
          source,
          { mutationStorage: storage, signal },
        );
        if (projection.stream.connectionGeneration() !== generation) {
          await client.close();
          throw new GenerationRetiredError("browser_realm");
        }
        return client;
      }
      return createFlameClient(
        createHttpTransport({
          baseUrl: endpoint,
          localToken,
          expectedScope: generation.process.storeNamespace,
          browser,
          streams,
        }),
        { capabilities: () => capabilities, mutationStorage: storage },
      );
    },
    access,
    stream: projection.stream,
    scope: projection.scope,
    bind(ctx: Parameters<typeof bindRuntimeEndpointConfiguration>[0]) {
      assertOpen();
      const binding = bindRuntimeEndpointConfiguration(
        ctx,
        (commit) => {
          void owner.replaceEndpoint(commit);
        },
        () => bootstrap().runtime,
        endpointChanged,
      );
      configuration = binding;
      const owner = projection.start({
        async inspect(signal) {
          if (binding.usesHostCredential() && !(await readHost(signal))) {
            signal.throwIfAborted();
            throw new GenerationRetiredError("host_bootstrap");
          }
          const selected = target();
          retireChanged(selected);
          return withProbe(selected, (client) => {
            const endpoint = selected.endpoint;
            const sidecar = createSidecarClient({ baseUrl: endpoint });
            return runtimeServiceInspector({ endpoint, client, sidecar }).inspect(signal);
          });
        },
      });
      const unsubscribe = projection.store.subscribe(({ process }, previous) => {
        // A socket can still reach the previous process at the same URL.
        // First discovery has no predecessor and can race the first read.
        if (previous.process && previous.process !== process) retire();
      });
      return {
        owner,
        dispose() {
          unsubscribe();
          owner.dispose();
          if (configuration === binding) {
            configuration = null;
            retire();
          }
        },
      };
    },
    useStoreNamespace: projection.useStoreNamespace,
    bootstrap,
    async initialize() {
      assertOpen();
      hostBootstrap = null;
      await readHost();
    },
    dispose() {
      if (disposal) return disposal;
      closed = true;
      projection.dispose();
      configuration = null;
      bootstrapLease = {};
      hostBootstrap = null;
      retire();
      disposal = Promise.all(retiring).then(() => {
        if (retirementFailures.length) {
          throw new AggregateError(retirementFailures, "Runtime connection cleanup failed");
        }
      });
      return disposal;
    },
  };
}
