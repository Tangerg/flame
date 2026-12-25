import { create } from "zustand";
import { createPublicationSlot } from "@/lib/publicationSlot";
import { type ServerCapabilities, type WireFeature } from "@flame/runtime-client";
import { type RuntimeServiceSnapshot } from "@/features/connection/application/runtimeService";
import {
  createRuntimeServiceController,
  type RuntimeConnectionInspection,
  type RuntimeConnectionInspector,
  type RuntimeServiceController,
  type RuntimeServiceFailure,
} from "@/features/connection/application/runtimeService";
import {
  RuntimeConnectionGeneration,
  RuntimeProcess,
  type RuntimeServerScope,
  type RuntimeStoreObserver,
  type RuntimeStream,
} from "@/features/connection/public/services";

interface RuntimeConnectionState {
  // The window keeps showing this process and what it can do until another one answers.
  process: RuntimeProcess | null;
  capabilities: ServerCapabilities | null;
  connection: RuntimeConnectionGeneration | null;
  /** The last connection that heard every change. */
  observing: RuntimeConnectionGeneration | null;
  service: RuntimeServiceSnapshot;
}

function initialConnectionState(): RuntimeConnectionState {
  return {
    process: null,
    capabilities: null,
    connection: null,
    observing: null,
    service: { phase: "checking", observation: null, failure: null },
  };
}

const storeOf = (state: RuntimeConnectionState) => state.process?.storeNamespace ?? null;

export function createRuntimeConnectionProjection() {
  const useRuntimeConnectionStore = create<RuntimeConnectionState>(() => initialConnectionState());

  function useServerFeature(feature: WireFeature): boolean {
    return (
      useRuntimeConnectionStore((state) => state.capabilities?.features.includes(feature)) === true
    );
  }

  function serverFeature(feature: WireFeature): boolean {
    return useRuntimeConnectionStore.getState().capabilities?.features.includes(feature) === true;
  }

  const capabilities = {
    useCapability: useServerFeature,
    hasCapability: serverFeature,
    current: () => useRuntimeConnectionStore.getState().capabilities,
  };

  interface RuntimeConnectionOwner extends RuntimeServerScope, RuntimeStream {
    replaceEndpoint(commit: () => void): Promise<void>;
    /** Tries a lost connection at once instead of after the next pause. */
    wake(): void;
    dispose(): void;
  }

  class RuntimeConnectionOwnerImplementation implements RuntimeConnectionOwner {
    readonly #controller: RuntimeServiceController;

    readonly #serverReplacementListeners = new Set<() => void>();

    constructor(inspector: RuntimeConnectionInspector<ServerCapabilities>) {
      this.#controller = createRuntimeServiceController(inspector, {
        checking: () => this.#checking(),
        replace: (inspection) => this.#replace(inspection),
        unavailable: (failure) => this.#unavailable(failure),
      });
    }

    refresh(): Promise<void> {
      return this.#ownsGeneration() ? this.#controller.refresh() : Promise.resolve();
    }

    process(): RuntimeProcess | null {
      return this.#ownsGeneration() ? useRuntimeConnectionStore.getState().process : null;
    }

    connectionGeneration(): RuntimeConnectionGeneration | null {
      return this.#ownsGeneration() ? useRuntimeConnectionStore.getState().connection : null;
    }

    catalogGeneration(): RuntimeConnectionGeneration | null {
      const connection = this.connectionGeneration();
      return useRuntimeConnectionStore.getState().observing === connection ? connection : null;
    }

    subscribeConnection(onChange: () => void): () => void {
      if (!this.#ownsGeneration()) return () => undefined;
      let current = useRuntimeConnectionStore.getState();
      return useRuntimeConnectionStore.subscribe((state) => {
        if (!this.#ownsGeneration()) return;
        const previous = current;
        current = state;
        if (
          state.process !== previous.process ||
          state.connection !== previous.connection ||
          state.observing !== previous.observing ||
          state.capabilities !== previous.capabilities
        )
          onChange();
      });
    }

    followStore(onStore: RuntimeStoreObserver): () => void {
      if (!this.#ownsGeneration()) return () => undefined;
      let namespace = storeOf(useRuntimeConnectionStore.getState());
      onStore(namespace, null);
      return useRuntimeConnectionStore.subscribe((state) => {
        const next = storeOf(state);
        if (!this.#ownsGeneration() || next === namespace) return;
        const previous = namespace;
        namespace = next;
        onStore(namespace, previous);
      });
    }

    subscribeReplacement(onReplace: () => void): () => void {
      if (!this.#ownsGeneration()) return () => undefined;
      this.#serverReplacementListeners.add(onReplace);
      return () => this.#serverReplacementListeners.delete(onReplace);
    }

    dispose(): void {
      const withdrawn = runtimeConnectionPublication.withdraw(this);
      this.#serverReplacementListeners.clear();
      this.#controller.dispose();
      if (withdrawn && !runtimeConnectionPublication.current()) {
        useRuntimeConnectionStore.setState(initialConnectionState(), true);
      }
    }

    replaceEndpoint(commit: () => void): Promise<void> {
      if (!this.#ownsGeneration()) return Promise.resolve();
      useRuntimeConnectionStore.setState(initialConnectionState(), true);
      commit();
      this.#announceReplacement();
      return this.#controller.replace();
    }

    openCatalogs(generation: RuntimeConnectionGeneration): void {
      if (this.connectionGeneration() === generation)
        useRuntimeConnectionStore.setState({ observing: generation });
    }

    reportConnectionLoss(expectedGeneration: RuntimeConnectionGeneration): void {
      if (this.connectionGeneration() !== expectedGeneration) return;
      useRuntimeConnectionStore.setState({
        connection: null,
        service: { phase: "reconnecting", observation: null, failure: null },
      });
      this.#controller.recover();
    }

    wake(): void {
      this.#controller.wake();
    }

    #ownsGeneration(): boolean {
      return runtimeConnectionPublication.owns(this);
    }

    #checking(): void {
      if (!this.#ownsGeneration()) return;
      useRuntimeConnectionStore.setState((state) => ({
        ...state,
        service: { ...state.service, phase: "checking", failure: null },
      }));
    }

    #replace(inspection: RuntimeConnectionInspection<ServerCapabilities>): void {
      if (!this.#ownsGeneration()) return;
      const current = useRuntimeConnectionStore.getState();
      const { processGeneration, endpoint, capabilities } = inspection;
      const known = current.process;
      const process =
        known?.id === processGeneration &&
        known.storeNamespace === capabilities.scope &&
        known.endpoint === endpoint
          ? known
          : new RuntimeProcess(processGeneration, capabilities.scope, endpoint);
      const replacedStore = known !== null && known.storeNamespace !== process.storeNamespace;
      useRuntimeConnectionStore.setState({
        process,
        capabilities,
        connection:
          current.connection?.process === process
            ? current.connection
            : new RuntimeConnectionGeneration(process),
        service: {
          phase: inspection.service.health,
          observation: inspection.service,
          failure: null,
        },
      });
      if (replacedStore) this.#announceReplacement();
    }

    #announceReplacement(): void {
      for (const listener of this.#serverReplacementListeners) listener();
    }

    #unavailable(failure: RuntimeServiceFailure): void {
      if (!this.#ownsGeneration()) return;
      useRuntimeConnectionStore.setState({
        connection: null,
        service: { phase: "unavailable", observation: null, failure },
      });
    }
  }

  const runtimeConnectionPublication =
    createPublicationSlot<RuntimeConnectionOwnerImplementation>();

  function startRuntimeConnection(
    inspector: RuntimeConnectionInspector<ServerCapabilities>,
  ): RuntimeConnectionOwner {
    const owner = new RuntimeConnectionOwnerImplementation(inspector);
    runtimeConnectionPublication.publish(owner, (predecessor) => predecessor.dispose());
    useRuntimeConnectionStore.setState(initialConnectionState(), true);
    void owner.refresh();
    return owner;
  }

  function dispose(): void {
    runtimeConnectionPublication.current()?.dispose();
  }

  const status = {
    useSnapshot: () => useRuntimeConnectionStore((state) => state.service),
    snapshot: () => useRuntimeConnectionStore.getState().service,
    refresh: () => runtimeConnectionPublication.current()?.refresh() ?? Promise.resolve(),
  };
  const current = () => {
    const owner = runtimeConnectionPublication.current();
    if (!owner) throw new Error("Runtime connection is not ready");
    return owner;
  };
  const stream: RuntimeStream = {
    process: () => runtimeConnectionPublication.current()?.process() ?? null,
    connectionGeneration: () =>
      runtimeConnectionPublication.current()?.connectionGeneration() ?? null,
    catalogGeneration: () => runtimeConnectionPublication.current()?.catalogGeneration() ?? null,
    subscribeConnection: (onChange) => current().subscribeConnection(onChange),
    openCatalogs: (generation) => runtimeConnectionPublication.current()?.openCatalogs(generation),
    reportConnectionLoss: (expected) =>
      runtimeConnectionPublication.current()?.reportConnectionLoss(expected),
  };
  const scope: RuntimeServerScope = {
    followStore: (onStore) => current().followStore(onStore),
    subscribeReplacement: (onReplace) => current().subscribeReplacement(onReplace),
  };
  return {
    store: useRuntimeConnectionStore,
    useStoreNamespace: () => useRuntimeConnectionStore(storeOf),
    capabilities,
    status,
    stream,
    scope,
    start: startRuntimeConnection,
    dispose,
  };
}
