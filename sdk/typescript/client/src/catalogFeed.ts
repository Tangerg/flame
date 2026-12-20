import type { CatalogStart, WatchRuntimeRequest } from "@flame/runtime-client/wire";
import { canonicalJSON } from "@frame/sdk/json";
import type { CatalogEvent } from "./stream";
import { createPushPullChannel } from "./channel";
import { RpcConnectionError, RpcProtocolError } from "./errors";
import { checkRequest } from "./request";
import { iterableOf, MAXIMUM_BUFFERED_CATALOG_EVENTS, type StreamingResult } from "./stream";
import { RUNTIME_WATCH_METHOD } from "./transport";

type CatalogSubscription = StreamingResult<CatalogStart, CatalogEvent>;

type OpenCatalog = (
  request: WatchRuntimeRequest,
  signal?: AbortSignal,
) => Promise<CatalogSubscription>;

class Subscriber {
  readonly #channel = createPushPullChannel<CatalogEvent>({
    capacity: MAXIMUM_BUFFERED_CATALOG_EVENTS,
  });
  readonly #cancellation: PromiseWithResolvers<never> | undefined;

  constructor(
    private readonly signal: AbortSignal | undefined,
    private readonly leave: (subscriber: Subscriber) => void,
  ) {
    this.#cancellation = signal && Promise.withResolvers<never>();
  }

  async open(acknowledgement: Promise<CatalogStart>): Promise<CatalogSubscription> {
    this.signal?.addEventListener("abort", this.#abort, { once: true });
    try {
      // Other subscribers can keep the shared opening alive after this observer leaves.
      const result = await (this.#cancellation
        ? Promise.race([acknowledgement, this.#cancellation.promise])
        : acknowledgement);
      this.signal?.throwIfAborted();
      return {
        result: structuredClone(result),
        events: iterableOf(this.#channel, this.#detach, this.signal),
      };
    } catch (error) {
      this.#cancel();
      throw error;
    }
  }

  fail(error: unknown): void {
    this.#channel.fail(error);
    this.#detach();
  }

  #abort = () => {
    this.#cancellation?.reject(this.signal?.reason);
    this.#cancel();
  };

  #cancel(): void {
    this.#channel.cancel();
    this.#detach();
  }

  #detach = () => {
    this.signal?.removeEventListener("abort", this.#abort);
    this.leave(this);
  };

  deliver(event: CatalogEvent): boolean {
    return this.#channel.tryPush(structuredClone(event));
  }
}

class SharedStream {
  readonly #subscribers = new Set<Subscriber>();
  readonly #controller = new AbortController();
  readonly #opened: Promise<CatalogStart>;

  constructor(
    request: WatchRuntimeRequest,
    open: OpenCatalog,
    private readonly ended: (stream: SharedStream) => void,
  ) {
    this.#opened = open(request, this.#controller.signal).then(({ result, events }) => {
      void this.#forward(events);
      return result;
    });
  }

  join(signal?: AbortSignal): Promise<CatalogSubscription> {
    const subscriber = new Subscriber(signal, this.#leave);
    this.#subscribers.add(subscriber);
    return subscriber.open(this.#opened);
  }

  #leave = (subscriber: Subscriber) => {
    if (!this.#subscribers.delete(subscriber) || this.#subscribers.size > 0) return;
    this.ended(this);
    this.#controller.abort();
  };

  async #forward(events: AsyncIterable<CatalogEvent>): Promise<void> {
    let failure: unknown = new RpcConnectionError("runtime subscription ended unexpectedly");
    try {
      for await (const event of events) {
        for (const subscriber of this.#subscribers) {
          if (!subscriber.deliver(event)) {
            subscriber.fail(
              new RpcConnectionError("runtime event consumer exceeded its bounded inbox"),
            );
          }
        }
      }
    } catch (error) {
      failure = error;
    }
    for (const subscriber of this.#subscribers) subscriber.fail(failure);
  }
}

// A stream belongs to one transport authority. Only identical scopes can
// share its readiness acknowledgement, events and cancellation lifetime.
export function createCatalogFeed(open: OpenCatalog): OpenCatalog {
  const streams = new Map<string, SharedStream>();
  return async (input, signal) => {
    signal?.throwIfAborted();
    const request = structuredClone(checkRequest(RUNTIME_WATCH_METHOD, input));
    const keys = new Set(request.topics.map((topic) => canonicalJSON(topic)));
    if (!keys.size || keys.size !== request.topics.length)
      throw new RpcProtocolError(RUNTIME_WATCH_METHOD, [
        { path: "$.topics", detail: "must be a non-empty list of unique scopes" },
      ]);
    const key = canonicalJSON(request);
    let stream = streams.get(key);
    if (!stream) {
      stream = new SharedStream(request, open, (ended) => {
        if (streams.get(key) === ended) streams.delete(key);
      });
      streams.set(key, stream);
    }
    return stream.join(signal);
  };
}
