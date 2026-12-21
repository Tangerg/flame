import { service } from "dougong/contracts";
import { settleBeforeAbort } from "@/lib/asyncOwnership";

export class RuntimeConnectionGeneration {
  #awaitingCatalog: Set<() => void> | null = new Set();
  #pluginChange = Promise.withResolvers<void>();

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
    this.invalidatePlugins();
    waiting?.forEach((notify) => notify());
  }

  // Capture the next wakeup before a read. Changes during that read then
  // coalesce into one refresh of this generation's installed contributions.
  async *pluginChanges(signal: AbortSignal): AsyncIterable<void> {
    let next = this.#pluginChange.promise;
    if (this.catalogReady && !signal.aborted) yield;
    while (!signal.aborted) {
      await settleBeforeAbort(next, signal);
      if (signal.aborted) return;
      next = this.#pluginChange.promise;
      yield;
    }
  }

  invalidatePlugins() {
    const pending = this.#pluginChange;
    this.#pluginChange = Promise.withResolvers<void>();
    pending.resolve();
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
