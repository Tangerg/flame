import { createFlameClient, type FlameClient } from "@flame/runtime-client";
import { createMemoryTransport } from "@flame/runtime-client/testing";
import type { Realm, PluginClientComponent, PluginInstallation } from "@flame/runtime-client/wire";
import type { ComponentReference } from "@flame/component-sdk";
import { componentExport } from "@flame/component-sdk/runtime-profile";
import {
  PROTOCOL,
  type AcquiredUse,
  type CommandID,
  type ExitScope,
  type LocalPlan,
  type Poll,
  type PollRequest,
  type ReadyReport,
} from "@frame/runtime/protocol";

export async function createCompositionTransport(
  installation: PluginInstallation,
  entry: PluginClientComponent,
) {
  const [{ default: moduleSource }, { default: moduleGraphSource }] = await Promise.all([
    import("../../../../examples/plugins/composition/provider/package/io.github.tangerg.flame/components/component.js?raw"),
    import("../../../../examples/plugins/composition/provider/package/io.github.tangerg.flame/components/modules.generated.json?raw"),
  ]);
  const moduleGraph = JSON.parse(moduleGraphSource) as {
    runtimeProfile: string;
    sharedSpecifiers: string[];
  };
  const bytes = new TextEncoder().encode(moduleSource);
  const hash = await crypto.subtle.digest("SHA-256", bytes);
  const digest = Array.from(new Uint8Array(hash), (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");
  const source: ComponentReference = {
    installationId: installation.id,
    release: installation.selected.digest,
    componentId: entry.id,
  };
  function requireSource(request: ComponentReference) {
    if (
      request.installationId !== source.installationId ||
      request.release !== source.release ||
      request.componentId !== source.componentId
    ) {
      throw new Error("composition fixture cannot admit an unrecorded component");
    }
  }
  const credential = "recorded-lab-credential";
  const session: Realm = {
    id: "lab-document",
    protocol: PROTOCOL,
    controlEndpoint: new URL("/lab/composition-control", location.origin).href,
    maximumMessageBytes: 1 << 20,
    preparationCapacity: 64,
    componentContract: {
      name: "io.github.tangerg.flame/component",
      version: "1",
      digest: "b".repeat(64),
      kind: "service",
      mode: "native",
    },
  };
  const plan: LocalPlan = {
    executionId: "composition",
    unit: {
      source: {
        installationId: installation.id,
        release: installation.selected.digest,
        unitId: "component/frame",
      },
      configurationJson: JSON.stringify({
        export: entry.export,
        componentId: entry.id,
        moduleProfile: moduleGraph.runtimeProfile,
        sharedModules: moduleGraph.sharedSpecifiers,
      }),
      module: { path: entry.entry, digest },
      imports: [],
      exports: [{ name: componentExport, contract: session.componentContract }],
    },
  };
  const prepared = Promise.withResolvers<ReadyReport>();
  const uses = new Map<string, AcquiredUse>();
  const grantedUse = ({ slot, turn }: CommandID) => `${slot}.${turn}`;
  let preparation: "idle" | "pending" | "ready" | "retired" = "idle";
  let sealed = false;
  let revision = 1;
  let advanced = Promise.withResolvers<void>();
  function advance() {
    revision++;
    advanced.resolve();
    advanced = Promise.withResolvers();
  }
  // Frame reads again as soon as it is answered, so an unchanged projection is held.
  async function poll({ after }: PollRequest, signal?: AbortSignal | null): Promise<Poll> {
    if (after === String(revision)) {
      const { promise, reject } = Promise.withResolvers<never>();
      const abort = () => reject(signal!.reason);
      signal?.addEventListener("abort", abort, { once: true });
      await Promise.race([advanced.promise, promise]).finally(() =>
        signal?.removeEventListener("abort", abort),
      );
    }
    return {
      realm: session.id,
      revision: String(revision),
      sealed,
      plans: preparation === "pending" && !sealed ? [plan] : [],
      fences: sealed ? [{ executionId: plan.executionId }] : [],
    };
  }

  const base = createFlameClient(createMemoryTransport());
  const client: FlameClient = {
    ...base,
    host: {
      ...base.host,
      openRealm: async () => ({ realm: session, credential }),
      acquire: async (request, options) => {
        if (request.realmId !== session.id || options.credential !== credential) {
          throw new Error("composition fixture authority differs");
        }
        if (sealed) throw new Error("composition fixture realm is closed");
        requireSource(request);
        if (preparation === "retired") throw new Error("composition fixture execution is retired");
        if (preparation === "idle") {
          preparation = "pending";
          advance();
        }
        const report = await prepared.promise;
        if (sealed) throw new Error("composition fixture realm is closed");
        const acquired = {
          id: grantedUse(request.command),
          owner: {
            executionId: plan.executionId,
            ...(request.parentUseId ? { useId: request.parentUseId } : {}),
          },
          objects: report.objects.map(({ objectId }) => objectId),
        };
        uses.set(acquired.id, acquired);
        return { context: request.context, acquired };
      },
      seal: async ({ realmId }, options) => {
        if (realmId !== session.id || options.credential !== credential) {
          throw new Error("composition fixture authority differs");
        }
        if (!sealed) {
          sealed = true;
          advance();
        }
        return { realmId, sealed, outstanding: uses.size };
      },
    },
    plugins: {
      ...base.plugins,
      asset: async (request) => {
        requireSource(request);
        if (request.path !== entry.entry || sealed) {
          throw new Error("composition fixture cannot read an unrecorded resource");
        }
        return {
          ref: digest,
          sha256: digest,
          bytes: String(bytes.length),
          purpose: "module",
          mediaType: "text/javascript",
        };
      },
    },
    content: {
      ...base.content,
      read: async ({ ref }) => {
        if (ref !== digest || sealed) {
          throw new Error("composition fixture cannot read an unrecorded resource");
        }
        return bytes;
      },
    },
    bindings: {
      ...base.bindings,
      point: async (request) => ({
        version: "1",
        matches: (request.order ?? []).map((source, index) => ({
          source,
          id: source.contributionId,
          contract: source.contract,
          value: { component: entry.id, props: { label: `Frame ${index + 1}` } },
        })),
      }),
    },
  };
  const originalFetch = window.fetch;
  // Only the recorded control endpoint is intercepted. Production Frame admission,
  // module evaluation, component composition and close proofs still execute.
  const fetchControl: typeof fetch = async (input, init) => {
    const url = input instanceof Request ? input.url : String(input);
    if (url !== session.controlEndpoint) return originalFetch.call(window, input, init);
    if (new Headers(init?.headers).get("authorization") !== `Bearer ${credential}`) {
      throw new Error("composition fixture control credential differs");
    }
    const { method, input: request } = JSON.parse(String(init?.body)) as {
      method: string;
      input: unknown;
    };
    let result: Poll | null = null;
    switch (method) {
      case "poll":
        result = await poll(request as PollRequest, init?.signal);
        break;
      case "admit": {
        const { executionId, useId } = request as ExitScope;
        if (executionId !== plan.executionId || (useId && !uses.has(useId))) {
          throw new Error("composition fixture cannot admit an unrecorded scope");
        }
        break;
      }
      case "ready":
        preparation = "ready";
        prepared.resolve(request as ReadyReport);
        break;
      case "withdraw":
        uses.delete(grantedUse(request as CommandID));
        break;
      case "prove": {
        const { useId } = request as ExitScope;
        if (useId) {
          uses.delete(useId);
        } else if (preparation !== "ready") {
          preparation = "retired";
          prepared.reject(new Error("composition fixture execution retired before publication"));
        }
        break;
      }
      default:
        throw new Error(`unmodelled composition control method: ${method}`);
    }
    return new Response(JSON.stringify(result), {
      headers: { "Content-Type": "application/json" },
    });
  };
  window.fetch = fetchControl;
  return {
    client,
    dispose() {
      if (window.fetch === fetchControl) window.fetch = originalFetch;
    },
  };
}
