import { service } from "dougong/contracts";
import type { TopicName } from "@flame/runtime-client/wire";

type CatalogListener = (topics: readonly TopicName[]) => void;

/** One Runtime process. Connections to it come and go, and what belongs to it stays. */
export class RuntimeProcess {
  readonly #announced = new Set<TopicName>();
  readonly #listeners = new Set<CatalogListener>();

  constructor(
    readonly id: string,
    readonly storeNamespace: string,
    readonly endpoint: string,
  ) {}

  announceCatalogs(topics: readonly TopicName[]) {
    for (const topic of topics) {
      this.#announced.add(topic);
    }
    for (const listener of this.#listeners) {
      listener(topics);
    }
  }

  /** A late listener starts with everything announced before it. */
  followCatalogs(listener: CatalogListener) {
    this.#listeners.add(listener);
    if (this.#announced.size) listener([...this.#announced]);
    return () => this.#listeners.delete(listener);
  }
}

/** One connection to a Runtime process. A read that outlives it may have missed a change. */
export class RuntimeConnectionGeneration {
  constructor(readonly process: RuntimeProcess) {}
}

export interface RuntimeStream {
  /** The last process reached. A lost connection to it changes nothing here. */
  process: () => RuntimeProcess | null;
  connectionGeneration: () => RuntimeConnectionGeneration | null;
  /** The connection once it hears every change, so that what is read now stays current. */
  catalogGeneration: () => RuntimeConnectionGeneration | null;
  subscribeConnection: (onChange: () => void) => () => void;
  openCatalogs: (generation: RuntimeConnectionGeneration) => void;
  reportConnectionLoss: (expectedGeneration: RuntimeConnectionGeneration) => void;
}

export const RUNTIME_STREAM = service<RuntimeStream>("flame.runtime.stream");

/** Calls back whenever one fact of the connection has another value. */
export function followRuntime<T>(
  stream: Pick<RuntimeStream, "subscribeConnection">,
  read: () => T,
  onChange: (value: T) => void,
): () => void {
  let current = read();
  return stream.subscribeConnection(() => {
    const next = read();
    if (next === current) return;
    current = next;
    onChange(next);
  });
}

export type RuntimeStoreObserver = (namespace: string | null, previous: string | null) => void;

export interface RuntimeServerScope {
  followStore(onStore: RuntimeStoreObserver): () => void;
  subscribeReplacement: (onReplace: () => void) => () => void;
}

export const RUNTIME_PLUGIN = "flame.builtin.runtime";

export const RUNTIME_SERVER_SCOPE = service<RuntimeServerScope>("flame.runtime.serverScope");
