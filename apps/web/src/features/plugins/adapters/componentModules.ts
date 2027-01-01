import type { HostContext, HostComponent } from "./componentContext";
import { createElement, type ComponentType, type ReactNode } from "react";
import { Lifetime, Service, defineUnit, sameContract } from "@frame/sdk";
import { parseJSON } from "@frame/sdk/json";
import {
  RealmError,
  connectRealm,
  type RealmSession,
  type RealmTransport,
  type Use,
} from "@frame/runtime/browser";
import { PROTOCOL, type PlannedUnit } from "@frame/runtime/protocol";
import {
  isErrorType,
  RpcConnectionError,
  type BrowserUse,
  componentRuntime,
  type ComponentClient,
  type FlameClient,
} from "@flame/runtime-client";
import type {
  RealmOpened,
  ComponentContext as WireContext,
  ComponentPlacement,
  PluginClientComponent,
  PluginInstallation,
  Use as AdmittedUse,
} from "@flame/runtime-client/wire";
import {
  isComponentDefinition,
  type ComponentDefinition,
  type ComponentReference,
  type PluginComponent,
} from "@flame/component-sdk";
import {
  componentExport,
  hostModuleProfile,
  hostModuleSpecifiers,
} from "@flame/component-sdk/runtime-profile";
import type { ContributionScope } from "@/extensions/definePlugin";
import { reportPluginError } from "@/extensions/errors";
import {
  NativeComponentMount,
  type ComponentAcquisition,
  type SourceComponent,
} from "./NativeComponentMount";
import { releaseComponent } from "./componentLifetime";
import { componentTiming } from "./componentTiming";
import {
  followRuntime,
  type RuntimeConnectionGeneration,
  type RuntimeProcess,
  type RuntimeStream,
} from "@/features/connection/public/services";
import { settleBeforeAbort } from "@/lib/asyncOwnership";

/** The signal ends when the component can no longer serve this host. */
export interface HostedComponent {
  component: HostComponent;
  signal: AbortSignal;
  reload(): Promise<void>;
}

/** Opens a client for one connection generation and its optional browser delegation. */
export type OpenBrowserRealmClient = (
  generation: RuntimeConnectionGeneration,
  browser?: BrowserUse,
  source?: ComponentReference,
  signal?: AbortSignal,
) => Promise<FlameClient | ComponentClient>;

interface RealmRPC {
  readonly generation: RuntimeConnectionGeneration;
  readonly client: FlameClient;
  readonly lifetime: Lifetime;
}

type RuntimeLine = Pick<
  RuntimeStream,
  "connectionGeneration" | "subscribeConnection" | "reportConnectionLoss"
>;

type DocumentPhase = "active" | "reloadRequired" | "retiring";

interface HeldComponent {
  readonly installationId: string;
  readonly placement: ComponentPlacement;
  /** Settles once its use is over, or came to nothing. */
  readonly ended: Promise<void>;
}

/** Where a person works with a plugin, rather than merely sees it. */
const PANELS = new Set<ComponentPlacement>(["workspaceView", "projectView"]);

// A component unit exports exactly the published component contract and imports nothing.
function assertComponentPlan(unit: PlannedUnit, contract: Service<SourceComponent>["ref"]): void {
  if (
    unit.imports.length ||
    unit.exports.length !== 1 ||
    unit.exports[0]!.name !== componentExport ||
    !sameContract(unit.exports[0]!.contract, contract)
  ) {
    throw new RealmError(
      "contract_mismatch",
      "Flame component plan differs from its published native component contract",
    );
  }
}

// Shared imports must come from this host's module profile, so the component
// renders with the host's React, SDK and UI instances.
function componentConfiguration(configurationJson: string): {
  componentId: string;
  export: string;
} {
  const configuration = parseJSON(configurationJson) as {
    componentId?: unknown;
    export?: unknown;
    moduleProfile?: unknown;
    sharedModules?: unknown;
  };
  if (
    !configuration ||
    typeof configuration.componentId !== "string" ||
    !configuration.componentId ||
    typeof configuration.export !== "string" ||
    !configuration.export
  ) {
    throw new RealmError(
      "contract_mismatch",
      "Flame component configuration omitted its declared identity or export",
    );
  }
  const { sharedModules, moduleProfile } = configuration;
  if (
    !Array.isArray(sharedModules) ||
    moduleProfile !== hostModuleProfile ||
    sharedModules.some(
      (specifier) =>
        typeof specifier !== "string" ||
        !hostModuleSpecifiers.some((approved) => approved === specifier),
    )
  ) {
    throw new RealmError(
      "contract_mismatch",
      "component shared imports differ from the current native host module profile",
    );
  }
  return { componentId: configuration.componentId, export: configuration.export };
}

/**
 * This adapter owns the actual window bootstrap. Frame owns plugin objects, work,
 * dependency protection and proofs. The private UI kernel only presents them.
 */
export class ComponentModules {
  readonly #bootstrap = new Lifetime("flame-browser-bootstrap");
  readonly #opening = Object.freeze({
    idempotencyKey: crypto.randomUUID(),
    resumeToken: crypto.randomUUID() + crypto.randomUUID(),
  });
  readonly #openClient: OpenBrowserRealmClient;
  readonly #wrap: (children: ReactNode) => ReactNode;
  #connection?: {
    readonly generation: RuntimeConnectionGeneration;
    readonly ready: Promise<void>;
  };
  #rpc?: RealmRPC;
  #line?: RuntimeLine;
  #host: RuntimeConnectionGeneration | null = null;
  #arrival = Promise.withResolvers<void>();
  #selectedHost?: RuntimeProcess;
  #session?: RealmOpened;
  readonly #clientId = crypto.randomUUID();
  readonly #sealKey = crypto.randomUUID();
  readonly #executions = new WeakMap<PlannedUnit, { executionId: string; componentId: string }>();
  readonly #held = new Set<HeldComponent>();
  #runtime?: RealmSession;
  #retiring?: Promise<void>;
  #left?: Promise<void>;
  #phase: DocumentPhase = "active";
  #ended = false;
  readonly #reloadListeners = new Set<() => void>();

  constructor(
    openClient: OpenBrowserRealmClient,
    wrap: (children: ReactNode) => ReactNode = (children) => children,
  ) {
    this.#openClient = openClient;
    this.#wrap = wrap;
  }

  readonly report = (error: unknown, diagnostics?: string): void => {
    reportPluginError("installed-components", "other", error, diagnostics);
  };

  follow(line: RuntimeLine): () => void {
    this.#line = line;
    this.#observeHost(line.connectionGeneration());
    return followRuntime(line, line.connectionGeneration, (host) => this.#observeHost(host));
  }

  #observeHost(host: RuntimeConnectionGeneration | null): void {
    const previous = this.reloadRequired();
    this.#host = host;
    if (host) {
      this.#selectedHost = host.process;
      this.#arrival.resolve();
      this.#arrival = Promise.withResolvers();
    }
    if (previous !== this.reloadRequired()) this.#announceReload();
    // An admitted Realm can owe exit proofs even when no component is mounted.
    if (host && this.#session && !this.#storeChanged() && !this.#bootstrap.signal.aborted) {
      void this.#connect(host).catch(this.report);
    }
  }

  #storeChanged(): boolean {
    return Boolean(
      this.#rpc &&
      this.#selectedHost &&
      this.#rpc.generation.process.storeNamespace !== this.#selectedHost.storeNamespace,
    );
  }

  #addressDisplaced({ process }: RuntimeConnectionGeneration): boolean {
    return (
      this.#selectedHost?.endpoint === process.endpoint &&
      this.#selectedHost.storeNamespace !== process.storeNamespace
    );
  }

  // What fails while its connection goes says nothing about the component.
  async #checkLine(generation: RuntimeConnectionGeneration): Promise<void> {
    if (this.#host !== generation || this.#rpc?.generation !== generation) return;
    await this.#rpc.client.runtime.describe().catch((error: unknown) => {
      if (error instanceof RpcConnectionError) this.#line?.reportConnectionLoss(generation);
    });
  }

  readonly reloadRequired = (): boolean => this.#phase !== "active" || this.#storeChanged();

  // The Runtime these components came from is gone, whoever answers now.
  readonly orphaned = (): boolean =>
    this.#phase !== "retiring" &&
    (this.#ended || this.#runtime?.connection === "cleanupOnly" || this.#storeChanged());

  /** Whether one of the plugin's panels is open in this window. */
  readonly holdsPanel = (installationId: string): boolean =>
    this.#heldOf(installationId).some(({ placement }) => PANELS.has(placement));

  /** Settles once this window uses no part of the plugin, and the Host knows. */
  async released(installationId: string): Promise<void> {
    await Promise.all(this.#heldOf(installationId).map(({ ended }) => ended));
    await this.#runtime?.flush();
  }

  #heldOf(installationId: string): HeldComponent[] {
    return Array.from(this.#held).filter((held) => held.installationId === installationId);
  }

  #hold(
    installationId: string,
    placement: ComponentPlacement,
    acquired: Promise<ComponentAcquisition>,
  ): void {
    const { promise: ended, resolve } = Promise.withResolvers<void>();
    const held = { installationId, placement, ended };
    this.#held.add(held);
    void ended.then(() => this.#held.delete(held));
    // The mount hears why nothing could be acquired.
    acquired.then(({ use }) => {
      use.lifetime.observeExit(({ status }) => {
        if (status === "released") resolve();
      });
    }, resolve);
  }

  #changePhase(phase: DocumentPhase): void {
    const previous = this.reloadRequired();
    this.#phase = phase;
    if (previous !== this.reloadRequired()) this.#announceReload();
  }

  #assertActive(): void {
    if (this.#phase === "active") return;
    throw new RealmError(
      "reload_required",
      "the previous browser authority requires a controlled Realm reload",
    );
  }

  #announceReload(): void {
    for (const listener of this.#reloadListeners) {
      listener();
    }
  }

  readonly subscribeReloadRequired = (listener: () => void): (() => void) => {
    this.#reloadListeners.add(listener);
    return () => this.#reloadListeners.delete(listener);
  };

  async #connect(generation: RuntimeConnectionGeneration): Promise<void> {
    this.#bootstrap.assertOpen();
    const previous = this.#connection;
    if (previous?.generation === generation) return previous.ready;
    const ready = this.#bootstrap
      .run(async (signal) => {
        // Wait for the old channel to settle. Its failure belongs to its own callers.
        await previous?.ready.catch(() => {});
        if (this.#host !== generation || this.#ended) return;
        if (this.#phase === "retiring" && !this.#session) return;
        await this.#attach(generation, signal);
      })
      .catch(async (error: unknown) => {
        if (this.#session && isErrorType(error, "realm_invalid")) {
          this.#endWithoutProof();
          return;
        }
        await this.#checkLine(generation);
        if (this.#host !== generation) return;
        this.#connection = undefined;
        throw error;
      });
    this.#connection = { generation, ready };
    return ready;
  }

  async #attach(generation: RuntimeConnectionGeneration, signal: AbortSignal): Promise<void> {
    if (this.#storeChanged()) {
      throw new RealmError(
        "reload_required",
        "an evaluated browser Realm belongs to its original Runtime store",
      );
    }
    const preceding = this.#rpc;
    let rpc = preceding;
    if (!rpc || rpc.generation !== generation) {
      const client = await this.#openClient(generation);
      const lifetime = this.#bootstrap.branch("realm-rpc");
      lifetime.cleanup(() => client.close());
      rpc = { generation, client, lifetime };
      this.#rpc = rpc;
      if (preceding) {
        const outcome = await preceding.lifetime.close();
        if (outcome.status !== "released") {
          throw new RealmError("close_unconfirmed", "previous browser Realm RPC has not released");
        }
      }
    }
    const { realm, transport } = await this.#openRealm(rpc, signal);
    if (!this.#runtime) {
      this.#runtime = this.#startRealm(realm, transport);
      return;
    }
    await this.#runtime.reconnect(transport);
    if (this.#runtime.connection === "cleanupOnly" && this.#phase === "active") {
      this.#changePhase("reloadRequired");
    }
  }

  #startRealm(realm: RealmOpened["realm"], transport: RealmTransport): RealmSession {
    const contract = new Service<SourceComponent>(realm.componentContract);
    return connectRealm({
      transport,
      modules: (unit, signal) => this.#openArtifact(unit, signal),
      preparationCapacity: realm.preparationCapacity,
      onError: this.report,
      seal: () => this.#seal(),
      resume: async () => (await this.#openRealm(this.#rpc!)).transport,
      load: async (plan, owner, modules) => {
        const { unit } = plan;
        assertComponentPlan(unit, contract.ref);
        if (!HTMLScriptElement.supports("importmap")) {
          throw new RealmError(
            "unavailable",
            "this client cannot share installed component modules",
          );
        }
        const configuration = componentConfiguration(unit.configurationJson);
        this.#executions.set(unit, {
          executionId: plan.executionId,
          componentId: configuration.componentId,
        });
        const timing = componentTiming();
        const exports = await modules
          .evaluate(plan, owner)
          .finally(() => this.#executions.delete(unit))
          .catch((error: unknown) => {
            if (
              error instanceof RealmError &&
              error.code === "reload_required" &&
              this.#phase === "active"
            ) {
              this.#changePhase("reloadRequired");
            }
            throw error;
          });
        timing?.("module");
        const component = exports[configuration.export];
        if (!component || (typeof component !== "function" && typeof component !== "object")) {
          throw new RealmError(
            "contract_mismatch",
            "declared React component export is unavailable",
          );
        }
        const view: SourceComponent = ({ instantiate, ...props }) => {
          const Entry = isComponentDefinition(component)
            ? instantiate(component, owner.signal)
            : component;
          return createElement(Entry as ComponentType<typeof props>, props);
        };
        return defineUnit({
          id: unit.source.unitId,
          imports: {},
          exports: { [componentExport]: contract },
          setup: () => ({ [componentExport]: view }),
        });
      },
      remote: () => {
        throw new RealmError(
          "contract_mismatch",
          "Flame component authoring declares no portable setup imports",
        );
      },
    });
  }

  // A window that slept while the Runtime stopped was settled without its answer.
  #endWithoutProof(): void {
    this.#ended = true;
    void this.#runtime?.close().catch(() => {});
    if (this.#phase === "active") this.#changePhase("reloadRequired");
  }

  async #openRealm(rpc: RealmRPC, signal?: AbortSignal) {
    if (this.#addressDisplaced(rpc.generation)) {
      throw new RealmError("unavailable", "the original Runtime store is unavailable");
    }
    const resumeRealmId = this.#session?.realm.id;
    const opened = await rpc.client.host.openRealm(
      { resumeToken: this.#opening.resumeToken, ...(resumeRealmId ? { resumeRealmId } : {}) },
      {
        idempotencyKey: resumeRealmId ? crypto.randomUUID() : this.#opening.idempotencyKey,
        signal,
      },
    );
    const transport = this.#transport(opened, rpc.generation);
    this.#session = opened;
    return { realm: opened.realm, transport };
  }

  #transport(
    { realm, credential }: RealmOpened,
    generation: RuntimeConnectionGeneration,
  ): RealmTransport {
    const endpoint = new URL(realm.controlEndpoint, generation.process.endpoint);
    if (
      realm.protocol !== PROTOCOL ||
      endpoint.origin !== new URL(generation.process.endpoint).origin ||
      endpoint.username ||
      endpoint.password ||
      endpoint.search ||
      endpoint.hash
    ) {
      throw new RealmError(
        "contract_mismatch",
        "Frame control must use the verified Runtime origin and protocol",
      );
    }
    return {
      endpoint: endpoint.href,
      credential,
      maximumMessageBytes: realm.maximumMessageBytes,
      fetch: (input, init) => {
        if (this.#addressDisplaced(generation)) {
          throw new RealmError(
            "unavailable",
            "the original Runtime store no longer serves this address",
          );
        }
        return fetch(input, { ...init, redirect: "error", keepalive: this.#phase === "retiring" });
      },
    };
  }

  async #openArtifact(unit: PlannedUnit, signal: AbortSignal) {
    const rpc = this.#rpc;
    const execution = this.#executions.get(unit);
    const opened = this.#session;
    if (!rpc || !execution || !opened || this.#addressDisplaced(rpc.generation)) {
      throw new RealmError("invalid_plan", "component execution has no current Frame plan");
    }
    const { componentId, executionId } = execution;
    const timing = componentTiming();
    const client = await this.#openClient(rpc.generation, {
      credential: opened.credential,
      use: `plan.${executionId}`,
    });
    try {
      const content = await client.plugins.asset(
        {
          installationId: unit.source.installationId,
          release: unit.source.release,
          componentId,
          path: unit.module.path,
        },
        signal,
      );
      if (content.purpose !== "module" || content.sha256 !== unit.module.digest) {
        throw new RealmError("invalid_plan", "asset does not match the approved module");
      }
      timing?.("asset");
      const bytes = await client.content.read(content, signal);
      timing?.("read");
      return { bytes, close() {} };
    } finally {
      await client.close();
    }
  }

  #context(scope: WireContext["scope"], context: HostContext): WireContext {
    switch (scope) {
      case "client":
        return { scope, clientId: this.#clientId };
      case "installation":
        return { scope, installationId: context.component.installationId };
      case "file":
        if (context.file) return { scope, ...context.file.source };
        break;
      case "workspace": {
        const workspace = context.workspace;
        if (!workspace) break;
        return { scope, workspaceId: workspace.workspaceId };
      }
      case "session": {
        const { sessionId, historyId } = context;
        if (sessionId && historyId) return { scope, sessionId, historyId };
        break;
      }
      case "toolResult": {
        const item = context.toolResult;
        if (item) {
          return { scope, sessionId: item.sessionId, historyId: item.historyId, itemId: item.id };
        }
        break;
      }
    }
    throw new RealmError("invalid_plan", `Missing captured ${scope} context`);
  }

  component(
    scope: ContributionScope,
    process: RuntimeProcess,
    installation: PluginInstallation,
    entry: PluginClientComponent,
  ): HostedComponent {
    const request = Object.freeze({
      installationId: installation.id,
      release: installation.selected.digest,
      componentId: entry.id,
    });
    const acquire = (context: HostContext, mountSignal: AbortSignal, parent?: Use) => {
      const acquired = acquireFromHost(context, mountSignal, parent);
      this.#hold(installation.id, entry.placement, acquired);
      return acquired;
    };
    const acquireFromHost = async (
      context: HostContext,
      mountSignal: AbortSignal,
      parent?: Use,
    ): Promise<ComponentAcquisition> => {
      const owners = AbortSignal.any([mountSignal, context.signal, scope.lifetime.signal]);
      for (;;) {
        owners.throwIfAborted();
        const generation = this.#host;
        if (generation?.process !== process) {
          await settleBeforeAbort(this.#arrival.promise, owners);
          continue;
        }
        const timing = componentTiming();
        await this.#connect(generation);
        timing?.("connect");
        if (this.#host !== generation) continue;
        owners.throwIfAborted();
        this.#assertActive();
        try {
          return await acquireOver(generation, timing, context, mountSignal, parent);
        } catch (error) {
          if (owners.aborted) throw error;
          await this.#checkLine(generation);
          if (this.#host === generation) throw error;
        }
      }
    };
    const acquireOver = async (
      generation: RuntimeConnectionGeneration,
      timing: ReturnType<typeof componentTiming>,
      context: HostContext,
      mountSignal: AbortSignal,
      parent?: Use,
    ): Promise<ComponentAcquisition> => {
      const rpc = this.#rpc!;
      const runtime = this.#runtime!;
      const { realm: session, credential } = this.#session!;
      const captured = this.#context(entry.scope, context);
      const intent = Object.freeze({
        ...request,
        realmId: session.id,
        context: captured,
        ...(parent ? { parentUseId: parent.scope.useId } : {}),
      });
      let admitted!: AdmittedUse;
      const admission = componentTiming();
      const use = await this.#bootstrap
        .run((owner) =>
          runtime.acquireFrom(async (command, signal) => {
            // One that waited for its turn can find the window in need of a reload.
            this.#assertActive();
            if (this.#host !== generation) {
              throw new RealmError(
                "unavailable",
                "component admission requires its original Host channel",
              );
            }
            admission?.("queue");
            admitted = await rpc.client.host.acquire(
              { ...intent, command },
              { credential, idempotencyKey: crypto.randomUUID(), signal },
            );
            admission?.("admit");
            return admitted.acquired;
          }, owner),
        )
        .catch((error: unknown) => {
          // The Host sees a cancelled setup. Only the browser can observe the retired module.
          if (this.#phase === "reloadRequired" && isErrorType(error, "binding_stale")) {
            throw new RealmError(
              "reload_required",
              "the installed module requires a new document",
              {
                cause: error,
              },
            );
          }
          throw error;
        });
      try {
        timing?.("acquire");
        if (parent) use.lifetime.dependsOn(parent.lifetime);
        const contract = new Service<SourceComponent>(session.componentContract);
        const objects = use.objects.filter(
          (reference) =>
            reference.name === componentExport && sameContract(reference.contract, contract.ref),
        );
        if (objects.length !== 1) {
          throw new RealmError(
            "contract_mismatch",
            "component Use must hold one exact component object",
          );
        }
        const delegate = await this.#openClient(
          generation,
          { credential, use: admitted.acquired.id },
          request,
          AbortSignal.any([mountSignal, scope.lifetime.signal, use.lifetime.signal]),
        );
        use.lifetime.cleanup(() => delegate.close());
        timing?.("delegate");
        if (!("componentMethods" in delegate)) {
          throw new RealmError("contract_mismatch", "component Use has no delegated discovery");
        }
        return {
          use,
          ...componentRuntime(delegate, admitted.context),
          reference: objects[0]!,
          contract,
          flush: () => runtime.flush(),
        };
      } catch (error) {
        await releaseComponent(use, () => runtime.flush()).catch(this.report);
        throw error;
      }
    };
    let constructed:
      | { definition: ComponentDefinition; component: PluginComponent; resources: AbortSignal }
      | undefined;
    const instantiate = (
      definition: ComponentDefinition,
      resources: AbortSignal,
    ): PluginComponent => {
      scope.lifetime.signal.throwIfAborted();
      this.#bootstrap.signal.throwIfAborted();
      resources.throwIfAborted();
      if (!constructed) {
        const controller = new AbortController();
        const signal = AbortSignal.any([
          scope.lifetime.signal,
          this.#bootstrap.signal,
          resources,
          controller.signal,
        ]);
        try {
          const component = definition.create(
            Object.freeze({ runtimeIdentity: process, component: request, signal }),
          );
          if (
            !component ||
            (typeof component !== "function" && typeof component !== "object") ||
            isComponentDefinition(component)
          ) {
            throw new RealmError(
              "contract_mismatch",
              "component source must construct a React component",
            );
          }
          const accepted = { definition, component, resources };
          constructed = accepted;
          signal.addEventListener(
            "abort",
            () => {
              if (constructed === accepted) constructed = undefined;
            },
            { once: true },
          );
        } catch (error) {
          controller.abort(error);
          throw error;
        }
      }
      if (constructed.definition !== definition || constructed.resources !== resources) {
        throw new RealmError(
          "contract_mismatch",
          "component factory changed within its admitted source",
        );
      }
      return constructed.component;
    };
    const component: HostComponent = (props) =>
      createElement(NativeComponentMount, {
        ...props,
        key: JSON.stringify([
          props.context.sessionId,
          props.context.historyId,
          props.context.workspace?.workspaceId,
          props.context.file?.source,
          props.context.toolResult?.id,
        ]),
        acquire,
        instantiate,
        wrap: this.#wrap,
        report: this.report,
      });
    return { component, signal: scope.lifetime.signal, reload: () => this.reload() };
  }

  // The browser is taking the document away, and what still runs in it ends with it. Proving that
  // exit by exit takes answers this document will not live to read.
  leave(): void {
    const rpc = this.#rpc;
    const opened = this.#session;
    if (
      !rpc ||
      !opened ||
      this.#bootstrap.signal.aborted ||
      this.#addressDisplaced(rpc.generation)
    ) {
      return;
    }
    this.#left ??= rpc.client.host
      .seal(
        { realmId: opened.realm.id, documentDestroyed: true },
        { credential: opened.credential, idempotencyKey: crypto.randomUUID() },
      )
      .then(() => {});
  }

  close(): Promise<void> {
    this.#retiring ??= Promise.resolve()
      .then(() => this.#close())
      .finally(() => {
        this.#retiring = undefined;
      });
    this.#changePhase("retiring");
    return this.#retiring;
  }

  async #seal(): Promise<void> {
    const rpc = this.#rpc!;
    const { realm: session, credential } = this.#session!;
    if (this.#ended || this.#addressDisplaced(rpc.generation)) return;
    await rpc.client.host.seal(
      { realmId: session.id },
      { credential, idempotencyKey: this.#sealKey },
    );
  }

  async #close(): Promise<void> {
    // Closing this client now would take the goodbye back.
    if (this.#left) return this.#left;
    if (this.#connection) await this.#connection.ready;
    if (!this.#ended) await this.#runtime?.close();
    const outcome = await this.#bootstrap.close();
    if (outcome.status !== "released") {
      throw new RealmError("close_unconfirmed", "browser control transport has not released");
    }
  }

  async reload(): Promise<void> {
    await this.close();
    location.reload();
  }
}
