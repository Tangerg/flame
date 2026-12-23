import { service } from "dougong/contracts";
import type { TopicName } from "@flame/runtime-client/wire";

export class RuntimeConnectionGeneration {
  #awaitingCatalog: Set<() => void> | null = new Set();
  #listeners = new Set<(topics: readonly TopicName[]) => void>();

  get catalogReady(): boolean {
    return this.#awaitingCatalog === null;
  }

  readonly subscribeCatalogReady = (listener: () => void) => {
    this.#awaitingCatalog?.add(listener);
    return () => this.#awaitingCatalog?.delete(listener);
  };

  openCatalog() {
    const waiting = this.#awaitingCatalog;
    this.#awaitingCatalog = null;
    waiting?.forEach((notify) => notify());
  }

  subscribeCatalogChanges(listener: (topics: readonly TopicName[]) => void) {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  }

  invalidateCatalog(topics: readonly TopicName[]) {
    for (const listener of this.#listeners) listener(topics);
  }

  private constructor(
    readonly processGeneration: string,
    readonly storeNamespace: string,
    readonly endpoint: string,
  ) {}

  static forProcess(
    processGeneration: string,
    storeNamespace: string,
    endpoint: string,
  ): RuntimeConnectionGeneration {
    return new RuntimeConnectionGeneration(processGeneration, storeNamespace, endpoint);
  }

  belongsTo(processGeneration: string, storeNamespace: string, endpoint: string): boolean {
    return (
      this.processGeneration === processGeneration &&
      this.storeNamespace === storeNamespace &&
      this.endpoint === endpoint
    );
  }
}

export interface RuntimeStream {
  connectionGeneration: () => RuntimeConnectionGeneration | null;
  subscribeConnection: (onChange: () => void) => () => void;
  reportConnectionLoss: (expectedGeneration: RuntimeConnectionGeneration) => void;
}

export const RUNTIME_STREAM = service<RuntimeStream>("flame.runtime.stream");

export function followRuntimeGeneration(
  ports: RuntimeStream,
  onAdvance: (generation: RuntimeConnectionGeneration | null) => void,
): () => void {
  let current = ports.connectionGeneration();
  return ports.subscribeConnection(() => {
    const next = ports.connectionGeneration();
    if (next === current) return;
    current = next;
    onAdvance(next);
  });
}

export type RuntimeStoreObserver = (namespace: string | null, previous: string | null) => void;

export interface RuntimeServerScope {
  followStore(onStore: RuntimeStoreObserver): () => void;
  subscribeReplacement: (onReplace: () => void) => () => void;
}

export const RUNTIME_PLUGIN = "flame.builtin.runtime";

export const RUNTIME_SERVER_SCOPE = service<RuntimeServerScope>("flame.runtime.serverScope");
