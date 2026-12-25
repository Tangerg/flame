import { type ClientBootstrap, type ClientHost } from "@/platform/host";
import { GenerationRetiredError } from "@/lib/asyncOwnership";
import { tupleKey } from "@/lib/tupleKey";
import {
  type FlameClient,
  type BrowserUse,
  type MutationJournalStorage,
  type SidecarClient,
  type StreamSocket,
} from "@flame/runtime-client";
import {
  createRuntimeEndpoint,
  type RuntimeEndpointTarget,
} from "@/features/connection/application/runtimeEndpoint";
import { bindRuntimeEndpointConfiguration } from "@/features/connection/adapters/runtimeEndpointConfiguration";
import { createRuntimeConnectionProjection } from "@/features/connection/adapters/runtimeConnectionProjection";
import { runtimeServiceInspector } from "@/features/connection/adapters/runtimeServiceInspector";
import { type RuntimeAccess } from "@/features/connection/public/runtime";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";

import {
  createHttpTransport,
  createFlameClient,
  connectComponentClient,
  type ComponentClient,
  createSidecarClient,
  createStreamSocket,
} from "@flame/runtime-client";
export function createRuntimeConnection(host: ClientHost, storage: MutationJournalStorage) {
  const projection = createRuntimeConnectionProjection();
  let configuration: ReturnType<typeof bindRuntimeEndpointConfiguration> | null = null;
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
    {
      read: () => configuration?.profile(),
      save: (profile, localToken) => {
        assertOpen();
        if (!configuration) throw new Error("Runtime endpoint is not ready");
        return configuration.register(profile, localToken);
      },
      forget: () => configuration?.forget() ?? false,
      async probe(target, signal) {
        const discover = async (selected: RuntimeEndpointTarget) => {
          const client = createFlameClient(
            createHttpTransport({
              baseUrl: selected.endpoint,
              localToken: selected.localToken,
              expectedScope: selected.expectedScope,
            }),
          );
          try {
            return (await client.runtime.describe(signal)).scope;
          } finally {
            await client.close();
          }
        };
        if (target.expectedScope) return discover(target);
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
    signature: string;
    client: FlameClient;
  } | null = null;
  let sidecar: { endpoint: string; client: SidecarClient } | null = null;
  let streaming: { endpoint: string; socket: StreamSocket } | null = null;
  const retiring = new Set<Promise<void>>();
  const retirementFailures: unknown[] = [];
  let hostBootstrap: ClientBootstrap | null = null;
  let bootstrapLease: object = {};
  let closed = false;
  let disposal: Promise<void> | undefined;
  const assertOpen = () => {
    if (closed) throw new Error("Runtime connection is closed");
  };
  const retire = (client: FlameClient) => {
    let closing!: Promise<void>;
    closing = client
      .close()
      .catch((error: unknown) => {
        retirementFailures.push(error);
      })
      .finally(() => retiring.delete(closing));
    retiring.add(closing);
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
    return true;
  };
  const target = (): RuntimeEndpointTarget => configuration?.read() ?? bootstrap().runtime;
  // The host and every component stream over one socket.
  const streamsAt = (endpoint: string) => {
    if (streaming?.endpoint === endpoint) return streaming.socket;
    streaming?.socket.close();
    const socket = createStreamSocket(endpoint);
    streaming = { endpoint, socket };
    return socket;
  };
  const clientAt = ({ endpoint: baseUrl, localToken, expectedScope }: RuntimeEndpointTarget) => {
    assertOpen();
    const signature = tupleKey(baseUrl, localToken ?? "", expectedScope ?? "");
    if (shared?.signature === signature) return shared.client;
    if (shared) retire(shared.client);
    const client = createFlameClient(
      createHttpTransport({ baseUrl, localToken, expectedScope, streams: streamsAt(baseUrl) }),
      { capabilities: projection.capabilities.current, mutationStorage: storage },
    );
    shared = { signature, client };
    return client;
  };
  const sidecarAt = (endpoint: string) => {
    assertOpen();
    if (sidecar?.endpoint === endpoint) return sidecar.client;
    const client = createSidecarClient({ baseUrl: endpoint });
    sidecar = { endpoint, client };
    return client;
  };
  return {
    client: () => clientAt(target()),
    async openBrowserRealmClient(
      generation: RuntimeConnectionGeneration,
      browser?: BrowserUse,
      source?: import("@flame/component-sdk").ComponentReference,
      signal?: AbortSignal,
    ): Promise<FlameClient | ComponentClient> {
      const { endpoint, localToken } = target();
      const capabilities = projection.capabilities.current();
      if (
        projection.stream.connectionGeneration() !== generation ||
        generation.process.endpoint !== endpoint ||
        !capabilities
      )
        throw new GenerationRetiredError("browser_realm");
      if (source) {
        if (!browser) throw new TypeError("Component acquisition requires an active browser use");
        const client = await connectComponentClient(
          createHttpTransport({
            baseUrl: endpoint,
            localToken,
            browser,
            streams: streamsAt(endpoint),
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
          streams: streamsAt(endpoint),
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
      );
      configuration = binding;
      const inspector = runtimeServiceInspector(() => {
        const selected = target();
        return {
          endpoint: selected.endpoint,
          client: clientAt(selected),
          sidecar: sidecarAt(selected.endpoint),
        };
      });
      const owner = projection.start({
        async inspect(signal) {
          if (binding.usesHostCredential() && !(await readHost(signal))) {
            signal.throwIfAborted();
            throw new GenerationRetiredError("host_bootstrap");
          }
          return inspector.inspect(signal);
        },
      });
      return {
        owner,
        dispose() {
          owner.dispose();
          if (configuration === binding) configuration = null;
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
      if (shared) retire(shared.client);
      shared = null;
      sidecar = null;
      disposal = Promise.all(retiring).then(() => {
        streaming?.socket.close();
        if (retirementFailures.length) {
          throw new AggregateError(retirementFailures, "Runtime connection cleanup failed");
        }
      });
      return disposal;
    },
  };
}
