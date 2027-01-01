import {
  reconnectPause,
  RpcConnectionError,
  RpcStreamError,
  runtimeFailure,
  type CatalogEvent,
  type FlameClient,
} from "@flame/runtime-client";
import type { WatchRuntimeRequest } from "@flame/runtime-client/wire";
import type { ComponentLifetime } from "./operations";

/** A rejected caller or invalid scope makes the previous result unusable. */
export function snapshotWithdrawn(error: unknown): boolean {
  const failure = runtimeFailure(error);
  if (failure?.recovery === "reauthorize") return true;
  switch (failure?.code) {
    case "forbidden":
    case "audience_forbidden":
    case "binding_stale":
    case "topic_invalid":
    case "source_changed":
      return true;
    default:
      return false;
  }
}

/** One outstanding read per key. Only its current owner can publish an answer. */
export class SnapshotReads<Key> {
  readonly #active = new Map<Key, AbortController>();

  cancel = (key: Key) => this.#active.get(key)?.abort();

  clear() {
    for (const read of this.#active.values()) {
      read.abort();
    }
    this.#active.clear();
  }

  async run<T, R>(
    key: Key,
    owners: readonly AbortSignal[],
    read: (signal: AbortSignal) => Promise<T>,
    publish: (answer: T) => R,
  ): Promise<R | undefined> {
    const request = new AbortController();
    const signal = AbortSignal.any([...owners, request.signal]);
    if (signal.aborted) return;
    this.cancel(key);
    this.#active.set(key, request);
    try {
      const answer = await read(signal);
      if (!signal.aborted) return publish(answer);
    } finally {
      if (this.#active.get(key) === request) this.#active.delete(key);
    }
  }
}

type TopicSource = { runtime: Pick<FlameClient["runtime"], "watch"> };

async function watchOnce(
  runtime: TopicSource,
  request: WatchRuntimeRequest,
  signal: AbortSignal,
  changed: (event?: CatalogEvent) => void,
): Promise<void> {
  const subscription = await runtime.runtime.watch(request, signal);
  const events = subscription.events[Symbol.asyncIterator]();
  try {
    if (signal.aborted) return;
    changed();
    while (!signal.aborted) {
      const event = await events.next();
      if (signal.aborted) return;
      if (event.done) {
        throw new RpcConnectionError("Runtime observation ended unexpectedly");
      }
      changed(event.value);
    }
  } finally {
    await events.return?.();
  }
}

/**
 * Reconnect until cancellation or a terminal failure. Call live on delivery
 * to reset the delay after a successful connection.
 */
export async function keepConnected(
  connect: (live: () => void) => Promise<unknown>,
  signal: AbortSignal,
  lost?: () => void,
): Promise<void> {
  let failures = 0;
  while (!signal.aborted) {
    try {
      await connect(() => {
        failures = 0;
      });
    } catch (error) {
      const reconnect =
        signal.aborted ||
        error instanceof RpcConnectionError ||
        (error instanceof RpcStreamError && error.reconnect);
      if (!reconnect) throw error;
    }
    if (signal.aborted) return;
    lost?.();
    await reconnectPause(failures++, signal);
  }
}

/**
 * Deliver each event and request a fresh read without an event whenever a
 * subscription starts, including after a disconnect.
 */
export function watchRuntimeTopics(
  runtime: TopicSource,
  request: WatchRuntimeRequest,
  signal: AbortSignal,
  changed: (event?: CatalogEvent) => void,
  lost?: () => void,
): Promise<void> {
  const captured = structuredClone(request);
  return keepConnected(
    (live) =>
      watchOnce(runtime, captured, signal, (event) => {
        live();
        changed(event);
      }),
    signal,
    lost,
  );
}

/**
 * A readable catalog can still show a snapshot while its event stream is unavailable.
 * Losing access also ends the reads that relied on the subscription.
 */
export function observeRuntimeSnapshot(
  context: ComponentLifetime & {
    readonly runtime: TopicSource;
  },
  request: WatchRuntimeRequest,
  read: (signal: AbortSignal, event?: CatalogEvent) => void,
  failed: (error: unknown) => void,
): () => void {
  const controller = new AbortController();
  const signal = AbortSignal.any([context.signal, controller.signal]);
  let started = false;
  const next = (event?: CatalogEvent) => {
    started = true;
    read(signal, event);
  };
  const readUnwatched = () => {
    if (!started) next();
  };
  void context
    .track(() =>
      watchRuntimeTopics(context.runtime, request, signal, next, readUnwatched),
    )
    .catch((error) => {
      if (signal.aborted) return;
      if (snapshotWithdrawn(error)) controller.abort(error);
      else readUnwatched();
      failed(error);
    });
  return () => controller.abort();
}
