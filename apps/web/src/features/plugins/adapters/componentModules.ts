import { createElement, type ComponentProps, type ComponentType, type ReactNode } from "react";
import { Lifetime, Service, FrameError, defineUnit, sameContract } from "@frame/sdk";
import { parseJSON } from "@frame/sdk/json";
import { ControlPump, HTTPControl, RealmModules, Runtime, type Use } from "@frame/sdk/browser";
import { type ObjectRef, type PlannedUnit } from "@frame/sdk/protocol";
import { type FlameClient, type MutationPromise } from "@flame/runtime-client";
import {
  type PluginBrowserSession,
  type PluginClientComponent,
  type PluginInstallation,
} from "@flame/runtime-client/wire";
import {
  isComponentDefinition,
  type ComponentDefinition,
  type PluginComponent,
} from "@flame/component-sdk";
import {
  componentExport,
  hostModuleProfile,
  hostModuleSpecifiers,
} from "@flame/component-sdk/runtime-profile";
import { type ContributionScope } from "@/extensions/definePlugin";
import { reportPluginError } from "@/extensions/errors";
import { NativeComponentMount } from "@/features/plugins/adapters/NativeComponentMount";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";

export interface LoadedComponent {
  component: PluginComponent;
  signal: AbortSignal;
  reload(): Promise<void>;
}

export interface ComponentAcquisition {
  readonly use: Use;
  readonly reference: ObjectRef;
  readonly contract: Service<SourceComponent>;
  flush(): Promise<void>;
}

export type SourceComponent = ComponentType<
  ComponentProps<PluginComponent> & {
    instantiate(definition: ComponentDefinition, resources: AbortSignal): PluginComponent;
  }
>;

type BrowserRealmClient = Pick<FlameClient, "close"> & {
  readonly plugins: Pick<
    FlameClient["plugins"],
    "openBrowserRealm" | "closeBrowserRealm" | "acquireComponent" | "readResource"
  >;
};

export type OpenBrowserRealmClient = (
  generation: RuntimeConnectionGeneration,
) => BrowserRealmClient;

interface RealmRPC {
  readonly generation: RuntimeConnectionGeneration;
  readonly client: BrowserRealmClient;
  readonly lifetime: Lifetime;
}

type DocumentPhase = "active" | "reloadRequired" | "retiring";

// A component unit exports exactly the published component contract and imports nothing.
function assertComponentPlan(unit: PlannedUnit, contract: Service<SourceComponent>["ref"]): void {
  if (
    unit.imports.length ||
    unit.exports.length !== 1 ||
    unit.exports[0]!.name !== componentExport ||
    !sameContract(unit.exports[0]!.contract, contract)
  )
    throw new FrameError(
      "contract_mismatch",
      "Flame component plan differs from its published native component contract",
    );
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
  )
    throw new FrameError(
      "contract_mismatch",
      "Flame component configuration omitted its declared identity or export",
    );
  const { sharedModules, moduleProfile } = configuration;
  if (
    !Array.isArray(sharedModules) ||
    moduleProfile !== hostModuleProfile ||
    sharedModules.some(
      (specifier) =>
        typeof specifier !== "string" ||
        !hostModuleSpecifiers.some((approved) => approved === specifier),
    )
  )
    throw new FrameError(
      "contract_mismatch",
      "component shared imports differ from the current native host module profile",
    );
  return { componentId: configuration.componentId, export: configuration.export };
}

// This adapter owns the actual window bootstrap. Frame owns plugin objects, work,
// dependency protection and proofs; the private UI kernel only presents them.
export class ComponentModules {
  readonly #bootstrap = new Lifetime("flame-browser-bootstrap");
  readonly #opening = Object.freeze({
    operationId: crypto.randomUUID(),
    resumeToken: crypto.randomUUID() + crypto.randomUUID(),
  });
  readonly #modules = new RealmModules((unit, signal) => this.#openArtifact(unit, signal));
  readonly #openClient: OpenBrowserRealmClient;
  readonly #wrap: (children: ReactNode) => ReactNode;
  #attachedGeneration?: RuntimeConnectionGeneration;
  #rpc?: RealmRPC;
  #selectedHost?: RuntimeConnectionGeneration;
  #session?: PluginBrowserSession;
  #runtime?: Runtime;
  #authorityAtOpen?: PluginBrowserSession["authority"];
  #controlLifetime?: Lifetime;
  #pump?: ControlPump;
  #connection?: Promise<void>;
  #openingMutation?: MutationPromise<PluginBrowserSession>;
  #closingMutation?: MutationPromise<void>;
  #sealed = false;
  #retiring?: Promise<void>;
  #phase: DocumentPhase = "active";
  // An acquisition completes only after this Realm's control pump prepares its plan.
  // Concurrent acquisitions can hold every browser connection to the Runtime origin
  // and starve the pump they wait for, so the Realm admits one at a time.
  #admissions: Promise<unknown> = Promise.resolve();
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

  observeHost(host: RuntimeConnectionGeneration | null): void {
    const previous = this.reloadRequired();
    this.#runtime?.disconnect();
    if (host) this.#selectedHost = host;
    if (previous !== this.reloadRequired()) this.#announceReload();
    // An admitted Realm can owe exit proofs even when no component is mounted.
    if (host && this.#session && !this.#storeChanged() && !this.#bootstrap.signal.aborted)
      void this.#connect(host).catch(this.report);
  }

  #storeChanged(): boolean {
    return Boolean(
      this.#rpc &&
      this.#selectedHost &&
      this.#rpc.generation.storeNamespace !== this.#selectedHost.storeNamespace,
    );
  }

  #addressDisplaced(host: RuntimeConnectionGeneration): boolean {
    return (
      this.#selectedHost?.endpoint === host.endpoint &&
      this.#selectedHost.storeNamespace !== host.storeNamespace
    );
  }

  readonly reloadRequired = (): boolean => this.#phase !== "active" || this.#storeChanged();

  #changePhase(phase: DocumentPhase): void {
    const previous = this.reloadRequired();
    this.#phase = phase;
    if (previous !== this.reloadRequired()) this.#announceReload();
  }

  #announceReload(): void {
    for (const listener of this.#reloadListeners) listener();
  }

  readonly subscribeReloadRequired = (listener: () => void): (() => void) => {
    this.#reloadListeners.add(listener);
    return () => this.#reloadListeners.delete(listener);
  };

  async #connect(generation: RuntimeConnectionGeneration): Promise<void> {
    this.#bootstrap.assertOpen();
    if (this.#connection) await this.#connection;
    const preceding = this.#rpc;
    if (preceding && preceding.generation.storeNamespace !== generation.storeNamespace)
      throw new FrameError(
        "reload_required",
        "an evaluated browser Realm belongs to its original Runtime store",
      );
    if (this.#phase === "retiring" && !this.#session)
      throw new FrameError("closed", "this document is retiring its browser Realm");
    if (this.#attachedGeneration === generation) return;
    this.#connection = this.#bootstrap
      .run(async (signal) => {
        this.#runtime?.disconnect();
        let rpc = preceding;
        if (!rpc || rpc.generation !== generation) {
          const client = this.#openClient(generation);
          const lifetime = this.#bootstrap.branch("realm-rpc");
          lifetime.cleanup(() => client.close());
          rpc = { generation, client, lifetime };
          this.#rpc = rpc;
          this.#attachedGeneration = undefined;
          this.#openingMutation = undefined;
          if (preceding) {
            const outcome = await preceding.lifetime.close();
            if (outcome.status !== "released")
              throw new FrameError(
                "close_unconfirmed",
                "previous browser Realm RPC has not released",
              );
          }
        }
        await this.#controlLifetime?.close();
        const request = {
          ...this.#opening,
          ...(this.#session ? { resume: this.#session.realm } : {}),
        };
        this.#openingMutation =
          this.#openingMutation && !this.#session
            ? this.#openingMutation.retry({ signal })
            : rpc.client.plugins.openBrowserRealm(request, signal);
        const session = await this.#openingMutation;
        const lifetime = this.#bootstrap.branch("realm-control");
        const control = new HTTPControl({
          endpoint: new URL(session.controlEndpoint, generation.endpoint).href,
          credential: session.credential,
          maximumMessageBytes: session.maximumMessageBytes,
          lifetime,
          fetch: (input, init) => {
            if (this.#addressDisplaced(generation))
              return Promise.reject(
                new FrameError(
                  "unavailable",
                  "the original Runtime store no longer serves this address",
                ),
              );
            return fetch(input, init);
          },
        });
        this.#session = session;
        this.#controlLifetime = lifetime;
        if (this.#runtime) {
          await this.#runtime.reconnect(control);
          if (this.#runtime.connection === "cleanupOnly" && this.#phase === "active")
            this.#changePhase("reloadRequired");
        } else {
          this.#authorityAtOpen = session.authority;
          const contract = new Service<SourceComponent>(session.componentContract);
          this.#runtime = new Runtime({
            authority: session.authority,
            realm: session.realm,
            control,
            proofCapacity: session.proofCapacity,
            load: async (unit, owner, plan) => {
              assertComponentPlan(unit, contract.ref);
              if (!HTMLScriptElement.supports("importmap"))
                throw new FrameError(
                  "unavailable",
                  "this client cannot share installed component modules",
                );
              const configuration = componentConfiguration(unit.configurationJson);
              const exports = await this.#modules.evaluate(unit, owner, plan);
              const component = exports[configuration.export];
              if (!component || (typeof component !== "function" && typeof component !== "object"))
                throw new FrameError(
                  "contract_mismatch",
                  "declared React component export is unavailable",
                );
              const view: SourceComponent = ({ instantiate, ...props }) => {
                const Entry = isComponentDefinition(component)
                  ? instantiate(component, owner.signal)
                  : (component as PluginComponent);
                return createElement(Entry, props);
              };
              return defineUnit({
                id: unit.instance.source.unitId,
                imports: {},
                exports: { [componentExport]: contract },
                setup: () => ({ [componentExport]: view }),
              });
            },
            remote: () => {
              throw new FrameError(
                "contract_mismatch",
                "Flame component authoring declares no portable setup imports",
              );
            },
          });
        }
        if (!this.#pump) {
          const pump = new ControlPump(this.#runtime, {
            intervalMilliseconds: session.pollIntervalMilliseconds,
            preparationCapacity: session.preparationCapacity,
            onError: this.report,
          });
          this.#pump = pump;
          const pumpOwner = this.#bootstrap.branch("realm-pump");
          void pumpOwner.run((signal) => pump.run(signal)).catch(this.report);
        }
        this.#attachedGeneration = generation;
      })
      .finally(() => {
        this.#connection = undefined;
      });
    await this.#connection;
  }

  async #openArtifact(unit: PlannedUnit, signal: AbortSignal) {
    const client = this.#rpc?.client;
    if (!client)
      throw new FrameError("invalid_plan", "component execution has no Flame artifact source");
    const { componentId } = componentConfiguration(unit.configurationJson);
    const resource = await client.plugins.readResource(
      {
        installationId: unit.instance.source.installationId,
        digest: unit.instance.source.release,
        componentId,
        path: unit.module.path,
      },
      signal,
    );
    // Frame evaluates these captured bytes as a data URL, so the module holds no Runtime resource.
    return {
      bytes: Uint8Array.from(atob(resource.body), (character) => character.charCodeAt(0)),
      close() {},
    };
  }

  async component(
    scope: ContributionScope,
    client: FlameClient,
    generation: RuntimeConnectionGeneration,
    installation: PluginInstallation,
    entry: PluginClientComponent,
  ): Promise<LoadedComponent> {
    scope.lifetime.signal.throwIfAborted();
    await this.#connect(generation);
    scope.lifetime.signal.throwIfAborted();
    if (this.#phase !== "active") {
      throw new FrameError(
        "reload_required",
        "the previous browser authority requires a controlled Realm reload",
      );
    }
    const request = Object.freeze({
      installationId: installation.id,
      digest: installation.selected.digest,
      componentId: entry.id,
    });
    const rpc = this.#rpc!;
    const runtime = this.#runtime!;
    const session = this.#session!;
    const acquire = async (parent?: Use): Promise<ComponentAcquisition> => {
      const operationId = crypto.randomUUID();
      const admission = this.#admissions.then(() =>
        this.#bootstrap.run((signal) => {
          scope.lifetime.signal.throwIfAborted();
          if (this.#phase !== "active" || runtime.connection !== "connected" || this.#rpc !== rpc)
            throw new FrameError(
              "unavailable",
              "component admission requires the current Host control channel",
            );
          return rpc.client.plugins.acquireComponent(
            {
              ...request,
              operationId,
              realm: session.realm,
              ...(parent ? { parentUseId: parent.id } : {}),
            },
            signal,
          );
        }),
      );
      this.#admissions = admission.catch(() => undefined);
      const grant = await admission;
      const use = await runtime.accept(grant);
      try {
        if (parent) use.lifetime.dependsOn(parent.lifetime);
        const contract = new Service<SourceComponent>(session.componentContract);
        const objects = use.objects.filter(
          (reference) =>
            reference.export.name === componentExport &&
            sameContract(reference.export.contract, contract.ref),
        );
        if (objects.length !== 1)
          throw new FrameError(
            "contract_mismatch",
            "component grant must identify one exact component object",
          );
        return { use, reference: objects[0]!, contract, flush: () => runtime.flushProofs() };
      } catch (error) {
        await use.close();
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
            Object.freeze({ runtimeIdentity: client, component: request, signal }),
          );
          if (
            !component ||
            (typeof component !== "function" && typeof component !== "object") ||
            isComponentDefinition(component)
          )
            throw new FrameError(
              "contract_mismatch",
              "component source must construct a React component",
            );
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
      if (constructed.definition !== definition || constructed.resources !== resources)
        throw new FrameError(
          "contract_mismatch",
          "component factory changed within its admitted source",
        );
      return constructed.component;
    };
    const component: PluginComponent = (props) =>
      createElement(NativeComponentMount, {
        ...props,
        acquire,
        instantiate,
        wrap: this.#wrap,
        report: this.report,
      });
    return { component, signal: scope.lifetime.signal, reload: () => this.reload() };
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

  async #close(): Promise<void> {
    if (this.#connection) await this.#connection;
    if (this.#session && this.#runtime) {
      const rpc = this.#rpc!;
      const displaced = this.#addressDisplaced(rpc.generation);
      if (displaced && this.#runtime.pendingProofs.length > 0)
        throw new FrameError(
          "close_unconfirmed",
          "restore the original Runtime store to deliver the browser Realm's pending exit proofs",
        );
      const original = this.#authorityAtOpen!;
      const { authority: attached } = this.#session;
      // A restarted Host can receive the original proofs after a local close,
      // even when Frame keeps reporting the connection as closed.
      if (
        !this.#sealed &&
        this.#runtime.connection !== "cleanupOnly" &&
        attached.id === original.id &&
        attached.epoch === original.epoch &&
        !displaced
      ) {
        this.#closingMutation = this.#closingMutation
          ? this.#closingMutation.retry()
          : rpc.client.plugins.closeBrowserRealm({ realm: this.#session.realm });
        await this.#closingMutation;
        this.#sealed = true;
        this.#closingMutation = undefined;
      }
      // Keep the control pump recoverable until the original release is proved.
      await this.#runtime.reload(() => {});
      await this.#pump!.close();
    }
    const outcome = await this.#bootstrap.close();
    if (outcome.status !== "released")
      throw new FrameError("close_unconfirmed", "browser control transport has not released");
  }

  async reload(): Promise<void> {
    await this.close();
    location.reload();
  }
}
