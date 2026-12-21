import { stringifyJSON } from "@frame/sdk/json";
import { createFlameClient, type FlameClient } from "@flame/runtime-client";
import { createMemoryTransport } from "@flame/runtime-client/testing";
import type { Realm, PluginClientComponent, PluginInstallation } from "@flame/runtime-client/wire";
import { type ComponentReference } from "@flame/component-sdk";
import { componentExport } from "@flame/component-sdk/runtime-profile";
import {
  PROTOCOL,
  type CloseProof,
  type LocalPlan,
  type ReadyReport,
  type UseGrant,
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
    )
      throw new Error("composition fixture cannot admit an unrecorded component");
  }
  const credential = "recorded-lab-credential";
  const session: Realm = {
    authority: { id: "lab-composition", epoch: "1" },
    id: "lab-document",
    protocol: PROTOCOL,
    controlEndpoint: new URL("/lab/composition-control", location.origin).href,
    maximumMessageBytes: 1 << 20,
    proofCapacity: 128,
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
    protocol: PROTOCOL,
    approvalToken: "recorded-composition-plan",
    authority: session.authority,
    realm: session.id,
    execution: { id: "composition", generation: "1" },
    scopeId: "composition",
    scopeGeneration: "1",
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
  const grants = new Map<string, UseGrant>();
  let preparation:
    { status: "idle" | "pending" | "retired" } | { status: "ready"; report: ReadyReport } = {
    status: "idle",
  };
  let sealed = false;

  const base = createFlameClient(createMemoryTransport());
  const client: FlameClient = {
    ...base,
    host: {
      ...base.host,
      openRealm: async () => ({ realm: session, credential }),
      acquire: async (request, options) => {
        if (request.realmId !== session.id || options.credential !== credential)
          throw new Error("composition fixture authority differs");
        const operationId = options.idempotencyKey;
        if (sealed) throw new Error("composition fixture realm is closed");
        requireSource(request);
        if (preparation.status === "retired")
          throw new Error("composition fixture execution is retired");
        if (preparation.status === "idle") preparation = { status: "pending" };
        const report = await prepared.promise;
        if (sealed) throw new Error("composition fixture realm is closed");
        const grant: UseGrant = {
          id: operationId,
          operationId: operationId,
          ...(request.parentUseId ? { parentUseId: request.parentUseId } : {}),
          approvalToken: `use:${operationId}`,
          authority: plan.authority,
          realm: plan.realm,
          execution: plan.execution,
          scopeId: plan.scopeId,
          scopeGeneration: plan.scopeGeneration,
          objects: report.objects.map(({ object }) => object),
        };
        grants.set(grant.id, grant);
        return {
          ...source,
          realmId: session.id,
          context: request.context,
          grant: { ...structuredClone(grant), objects: [...grant.objects] },
        };
      },
      seal: async ({ realmId }, options) => {
        if (realmId !== session.id || options.credential !== credential)
          throw new Error("composition fixture authority differs");
        sealed = true;
        return { realmId, sealed, outstanding: grants.size };
      },
    },
    plugins: {
      ...base.plugins,
      asset: async (request) => {
        requireSource(request);
        if (request.path !== entry.entry || sealed)
          throw new Error("composition fixture cannot read an unrecorded resource");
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
        if (ref !== digest || sealed)
          throw new Error("composition fixture cannot read an unrecorded resource");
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
    if (new Headers(init?.headers).get("authorization") !== `Bearer ${credential}`)
      throw new Error("composition fixture control credential differs");
    const message = JSON.parse(String(init?.body)) as { method: string; input: unknown };
    let result: unknown = null;
    switch (message.method) {
      case "poll":
        result = {
          authority: session.authority,
          realm: session.id,
          revision: "1",
          plans: preparation.status === "pending" && !sealed ? [plan] : [],
          fences: sealed ? [{ scopeId: plan.scopeId, scopeGeneration: plan.scopeGeneration }] : [],
        };
        break;
      case "admitPlan":
        result = {
          authority: plan.authority,
          realm: plan.realm,
          execution: plan.execution,
          decision: "admitted",
        };
        break;
      case "ready":
        preparation = { status: "ready", report: message.input as ReadyReport };
        prepared.resolve(preparation.report);
        result = { decision: "accepted" };
        break;
      case "validateUse": {
        const grant = message.input as UseGrant;
        if (stringifyJSON(grant) !== stringifyJSON(grants.get(grant.id)))
          throw new Error("composition fixture received an unrecorded grant");
        break;
      }
      case "prove": {
        const proof = message.input as CloseProof;
        if (proof.scopeKind === "execution" && preparation.status !== "ready") {
          preparation = { status: "retired" };
          prepared.reject(new Error("composition fixture execution retired before publication"));
        }
        result = {
          authority: session.authority,
          closeId: proof.closeId,
          recorded: true,
        };
        break;
      }
      default:
        throw new Error(`unmodelled composition control method: ${message.method}`);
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
