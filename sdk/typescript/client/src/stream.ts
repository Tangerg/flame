import { canonicalJSON } from "@frame/sdk/json";
import { createPushPullChannel, type PushPullChannel } from "./channel";
import { observeNotifications, type RpcClient, type StreamObservation } from "./client";
import type {
  WireParams,
  WireResult,
  WireStreamingMethodName,
} from "@flame/runtime-client/methods";
import {
  RUNTIME_WATCH_EVENT,
  SHELLS_WATCH_EVENT,
  SESSIONS_WATCH_EVENT,
  type CatalogEvent,
  type WatchRuntimeRequest,
  type CatalogStart,
  type WatchSessionRequest,
  type SessionEvent,
  type SessionView,
  type WatchShellRequest,
  type ShellEvent,
  type ShellStart,
} from "@flame/runtime-client/wire";
import { protocolViolation, RpcConnectionError } from "./errors";

/** Release the channel when its reader exits early, fails or cancels. */
export function iterableOf<T>(
  channel: PushPullChannel<T>,
  cleanup: () => void,
  signal?: AbortSignal,
): AsyncIterable<T> {
  return {
    [Symbol.asyncIterator]() {
      const inner = channel.iterator();
      const cancel = (): IteratorResult<T> => {
        channel.cancel();
        cleanup();
        return { value: undefined as never, done: true };
      };
      return {
        [Symbol.asyncIterator]() {
          return this;
        },
        next: async (): Promise<IteratorResult<T>> => {
          if (signal?.aborted) return cancel();
          try {
            const result = await inner.next();
            if (result.done) cleanup();
            return result;
          } catch (error) {
            cleanup();
            throw error;
          }
        },
        return: async () => cancel(),
      };
    },
  };
}

function eventStream<T>(channel: PushPullChannel<T>, parent?: AbortSignal) {
  const controller = new AbortController();
  const signal = parent ? AbortSignal.any([parent, controller.signal]) : controller.signal;
  const stop = () => {
    parent?.removeEventListener("abort", dispose);
    controller.abort();
  };
  const dispose = () => {
    channel.cancel();
    stop();
  };
  if (parent?.aborted) {
    dispose();
  } else {
    parent?.addEventListener("abort", dispose, { once: true });
  }

  return {
    signal,
    dispose,
    events: iterableOf(channel, stop, parent),
    finish() {
      channel.close();
      stop();
    },
    fail(error: Error) {
      channel.fail(error);
      stop();
    },
  };
}

/** Require a continuous byte range from the acknowledged offset through process exit. */
export function streamShellOutput(signal?: AbortSignal) {
  const channel = createPushPullChannel<ShellEvent>({ capacity: 0 });
  const stream = eventStream(channel, signal);
  const mismatch = () =>
    protocolViolation("shell watch", "$", "inconsistent process or byte interval");
  return {
    ...stream,
    observe(start: ShellStart, request: WatchShellRequest) {
      const { shellId } = request;
      if (
        start.shell.id !== shellId ||
        start.shell.sessionId !== request.sessionId ||
        start.from !== (request.offset ?? "0")
      ) {
        throw mismatch();
      }
      let at = start.from;
      let more = true;
      const end = (error?: Error) =>
        stream.fail(error ?? new RpcConnectionError("shell stream ended without an exit"));
      return observeNotifications(SHELLS_WATCH_EVENT, {
        async next(event) {
          if (event.exit) {
            if (more || event.exit.shellId !== shellId || event.exit.next !== at) {
              stream.fail(mismatch());
              return;
            }
            if (await channel.send(event)) stream.finish();
            return;
          }
          const page = event.data;
          let bytes;
          try {
            bytes = atob(page.bytes);
          } catch {
            stream.fail(mismatch());
            return;
          }
          if (
            page.shellId !== shellId ||
            page.offset !== at ||
            btoa(bytes) !== page.bytes ||
            BigInt(page.next) - BigInt(page.offset) !== BigInt(bytes.length) ||
            (page.hasMore && bytes.length === 0)
          ) {
            stream.fail(mismatch());
            return;
          }
          at = page.next;
          more = page.hasMore;
          await channel.send(event);
        },
        fail: stream.fail,
        end,
      });
    },
  };
}

/** Follow one session history until the Runtime asks the reader to reset. */
export function streamSession(signal?: AbortSignal) {
  const channel = createPushPullChannel<SessionEvent>({ capacity: 0 });
  const stream = eventStream(channel, signal);
  return {
    ...stream,
    observe(start: SessionView, request: WatchSessionRequest) {
      const { id, historyId } = start.info.card.session;
      if (id !== request.sessionId) {
        throw protocolViolation(
          "session watch",
          "$.info.card.session.id",
          "does not match the watched session",
        );
      }
      const end = (error?: Error) =>
        stream.fail(error ?? new RpcConnectionError("session subscription ended unexpectedly"));
      return observeNotifications(SESSIONS_WATCH_EVENT, {
        async next(event, metadata) {
          const session = event.change?.info.card.session;
          if (session && (session.id !== id || session.historyId !== historyId)) {
            stream.fail(
              protocolViolation(
                "session change",
                "$.change.info.card.session",
                "does not match the watched session",
                metadata?.requestId,
              ),
            );
            return;
          }
          if ((await channel.send(event)) && event.reset) stream.finish();
        },
        fail: stream.fail,
        end,
      });
    },
  };
}

/** Pending catalog events allowed per reader before it must resubscribe. */
export const MAXIMUM_BUFFERED_CATALOG_EVENTS = 64;

/** Accept events only for the topics acknowledged by this subscription. */
export function streamCatalog(signal?: AbortSignal) {
  const channel = createPushPullChannel<CatalogEvent>({
    capacity: MAXIMUM_BUFFERED_CATALOG_EVENTS,
  });
  const stream = eventStream(channel, signal);
  return {
    ...stream,
    observe(start: CatalogStart, request: WatchRuntimeRequest) {
      const topics = new Set(request.topics.map((t) => canonicalJSON(t)));
      if (canonicalJSON(start.topics) !== canonicalJSON(request.topics)) {
        throw protocolViolation("catalog start", "$.topics", "does not match the requested scopes");
      }
      const end = (error?: Error) =>
        stream.fail(error ?? new RpcConnectionError("catalog subscription ended unexpectedly"));
      return observeNotifications(RUNTIME_WATCH_EVENT, {
        next(event) {
          const scopes = event.invalidate ? [event.invalidate.topic] : event.resync.topics;
          if (scopes.some((topic) => !topics.has(canonicalJSON(topic)))) {
            stream.fail(
              protocolViolation("catalog event", "$", "outside the acknowledged subscription"),
            );
            return;
          }
          if (!channel.tryPush(event)) {
            stream.fail(
              new RpcConnectionError("catalog event consumer exceeded its bounded inbox"),
            );
          }
        },
        fail: stream.fail,
        end,
      });
    },
  };
}

/** The initial response and the events that follow it on the same call. */
export interface StreamingResult<R, E> {
  result: R;
  events: AsyncIterable<E>;
}

/** Bind the event reader to the acknowledgement and release it if setup fails. */
export async function openWatch<M extends WireStreamingMethodName, E>(
  call: RpcClient["call"],
  method: M,
  params: WireParams<M>,
  stream: {
    signal: AbortSignal;
    events: AsyncIterable<E>;
    observe: (result: WireResult<M>, request: WireParams<M>) => StreamObservation;
    dispose(): void;
  },
): Promise<StreamingResult<WireResult<M>, E>> {
  try {
    const result = await call(method, params, { signal: stream.signal, observe: stream.observe });
    return { result, events: stream.events };
  } catch (error) {
    stream.dispose();
    throw error;
  }
}
