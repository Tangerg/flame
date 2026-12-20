import { createPushPullChannel, type PushPullChannel } from "./channel";
import { observeNotifications } from "./client";
import {
  type RuntimeEvent,
  type WatchSessionRequest,
  type WatchStart,
  type ViewChange,
  type SessionReset,
  type PreviewDelta,
  type PreviewEnd,
  type ReadSessionShellRequest,
  type SessionShellOutput,
} from "@flame/runtime-client/wire";
import {
  NOTIFICATIONS_RUNTIME_EVENT,
  NOTIFICATIONS_SHELL_OUTPUT,
  SESSION_CHANGE,
  SESSION_RESET,
  SESSION_PREVIEW,
  SESSION_PREVIEW_END,
} from "@flame/runtime-client/wire";
import { RpcConnectionError, RpcProtocolError } from "./errors";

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
  if (parent?.aborted) dispose();
  else parent?.addEventListener("abort", dispose, { once: true });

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

export function streamShellOutput(request: ReadSessionShellRequest, signal?: AbortSignal) {
  const { shellId } = request;
  let offset = request.offset ?? 0;
  const channel = createPushPullChannel<SessionShellOutput>({ capacity: 0 });
  const stream = eventStream(channel, signal);
  return {
    ...stream,
    observe: () =>
      observeNotifications(NOTIFICATIONS_SHELL_OUTPUT, {
        async next(page, metadata) {
          if (
            page.shellId !== shellId ||
            page.offset !== offset ||
            page.nextOffset < offset ||
            (page.hasMore && page.nextOffset === offset)
          ) {
            stream.fail(
              new RpcProtocolError(
                "Shell output",
                [{ path: "$", detail: "does not match the requested log and offset" }],
                metadata?.requestId,
              ),
            );
            return;
          }
          offset = page.nextOffset;
          const terminal =
            !page.hasMore && (page.exit !== undefined || page.dropped || !!page.issue);
          if ((await channel.send(page)) && terminal) stream.finish();
        },
        fail: stream.fail,
        end: (error) =>
          stream.fail(error ?? new RpcConnectionError("shell output ended before the final page")),
      }),
  };
}

export type SessionEvent =
  | { change: ViewChange; reset?: never; preview?: never; previewEnd?: never }
  | { reset: SessionReset; change?: never; preview?: never; previewEnd?: never }
  | { preview: PreviewDelta; previewEnd?: never; change?: never; reset?: never }
  | { previewEnd: PreviewEnd; preview?: never; change?: never; reset?: never };

export function streamSession(request: WatchSessionRequest, signal?: AbortSignal) {
  const channel = createPushPullChannel<SessionEvent>({ capacity: 0 });
  const stream = eventStream(channel, signal);
  return {
    ...stream,
    observe(start: WatchStart) {
      const snapshot =
        start.kind === "snapshot" &&
        !start.after &&
        start.view?.info.card.session.id === request.sessionId &&
        !!start.view.cursor;
      const replay =
        start.kind === "replay" && !!start.after && start.after === request.after && !start.view;
      if (!snapshot && !replay) {
        throw new RpcProtocolError("session watch", [
          { path: "$", detail: "invalid initial position" },
        ]);
      }
      let position = start.view?.cursor ?? start.after;
      const end = (error?: Error) =>
        stream.fail(error ?? new RpcConnectionError("session subscription ended unexpectedly"));
      const changes = observeNotifications(SESSION_CHANGE, {
        async next(change, metadata) {
          const frame = metadata?.eventStream;
          if (
            (change.info && change.info.card.session.id !== request.sessionId) ||
            change.previous !== position ||
            change.cursor === position ||
            (frame && (!frame.idSet || frame.cursor !== change.cursor))
          ) {
            stream.fail(
              new RpcProtocolError(
                "session change",
                [{ path: "$.cursor", detail: "does not continue the acknowledged view" }],
                metadata?.requestId,
              ),
            );
            return;
          }
          if (await channel.send({ change })) position = change.cursor;
        },
        fail: stream.fail,
        end,
      });
      const previews = observeNotifications(SESSION_PREVIEW, {
        async next(preview) {
          await channel.send({ preview });
        },
        fail: stream.fail,
        end,
      });
      const boundaries = observeNotifications(SESSION_PREVIEW_END, {
        async next(previewEnd) {
          await channel.send({ previewEnd });
        },
        fail: stream.fail,
        end,
      });
      const resets = observeNotifications(SESSION_RESET, {
        async next(reset, metadata) {
          if (!reset.reason || metadata?.eventStream?.idSet) {
            stream.fail(
              new RpcProtocolError(
                "session reset",
                [{ path: "$", detail: "invalid terminal position" }],
                metadata?.requestId,
              ),
            );
            return;
          }
          if (await channel.send({ reset })) stream.finish();
        },
        fail: stream.fail,
        end,
      });
      return {
        deliver(...args: Parameters<typeof changes.deliver>) {
          switch (args[0].method) {
            case SESSION_PREVIEW:
              return previews.deliver(...args);
            case SESSION_PREVIEW_END:
              return boundaries.deliver(...args);
            case SESSION_RESET:
              return resets.deliver(...args);
            default:
              return changes.deliver(...args);
          }
        },
        end,
      };
    },
  };
}

export const MAXIMUM_BUFFERED_RUNTIME_EVENTS = 64;

export function streamRuntimeEvents(signal?: AbortSignal) {
  const channel = createPushPullChannel<RuntimeEvent>({
    capacity: MAXIMUM_BUFFERED_RUNTIME_EVENTS,
  });
  const stream = eventStream(channel, signal);
  let nextSequence = 1;
  return {
    ...stream,
    observe: () =>
      observeNotifications(NOTIFICATIONS_RUNTIME_EVENT, {
        next({ event }, metadata) {
          if (event.sequence !== nextSequence) {
            stream.fail(
              new RpcProtocolError(
                "Runtime event",
                [
                  {
                    path: "$.event.sequence",
                    detail: `expected ${nextSequence}, got ${event.sequence}`,
                  },
                ],
                metadata?.requestId,
              ),
            );
            return;
          }
          nextSequence++;
          if (!channel.tryPush(event)) {
            stream.fail(
              new RpcConnectionError("runtime event consumer exceeded its bounded inbox"),
            );
          }
        },
        fail: stream.fail,
        end: (error) =>
          stream.fail(error ?? new RpcConnectionError("runtime subscription ended unexpectedly")),
      }),
  };
}

export interface StreamingResult<R, E> {
  result: R;
  events: AsyncIterable<E>;
}

export async function callOrDispose<R>(
  stream: { dispose: () => void },
  call: () => Promise<R>,
): Promise<R> {
  try {
    return await call();
  } catch (err) {
    stream.dispose();
    throw err;
  }
}
