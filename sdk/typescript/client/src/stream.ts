import { canonicalJSON } from "@frame/sdk/json";
import { createPushPullChannel, type PushPullChannel } from "./channel";
import { observeNotifications } from "./client";
import {
  type Invalidation,
  type CatalogResync,
  type WatchRuntimeRequest,
  type CatalogStart,
  type WatchSessionRequest,
  type WatchStart,
  type ViewChange,
  type SessionView,
  type SessionReset,
  type PreviewDelta,
  type PreviewEnd,
  type WatchShellRequest,
  type ShellStart,
  type ShellData,
  type ShellExit,
  type ShellGap,
} from "@flame/runtime-client/wire";
import {
  CATALOG_INVALIDATE,
  CATALOG_RESYNC,
  SHELL_DATA,
  SHELL_EXIT,
  SHELL_GAP,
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

export type ShellEvent =
  | { data: ShellData; exit?: never; gap?: never }
  | { exit: ShellExit; data?: never; gap?: never }
  | { gap: ShellGap; data?: never; exit?: never };

export function streamShellOutput(request: WatchShellRequest, signal?: AbortSignal) {
  const channel = createPushPullChannel<ShellEvent>({ capacity: 0 });
  const stream = eventStream(channel, signal);
  const mismatch = () =>
    new RpcProtocolError("shell watch", [
      { path: "$", detail: "inconsistent process or byte interval" },
    ]);
  return {
    ...stream,
    observe(start: ShellStart) {
      const { shellId } = request;
      if (
        start.shell.id !== shellId ||
        start.shell.sessionId !== request.sessionId ||
        start.from !== (request.offset ?? start.shell.first)
      )
        throw mismatch();
      let at = start.from;
      let more = true;
      const end = (error?: Error) =>
        stream.fail(error ?? new RpcConnectionError("shell stream ended without an exit or gap"));
      const data = observeNotifications(SHELL_DATA, {
        async next(page) {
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
          await channel.send({ data: page });
        },
        fail: stream.fail,
        end,
      });
      const exit = observeNotifications(SHELL_EXIT, {
        async next(value) {
          if (more || value.shellId !== shellId || value.next !== at) {
            stream.fail(mismatch());
            return;
          }
          if (await channel.send({ exit: value })) stream.finish();
        },
        fail: stream.fail,
        end,
      });
      const gap = observeNotifications(SHELL_GAP, {
        async next(value) {
          if (
            value.requested !== at ||
            BigInt(value.first) <= BigInt(at) ||
            BigInt(value.next) < BigInt(value.first)
          ) {
            stream.fail(mismatch());
            return;
          }
          if (await channel.send({ gap: value })) stream.finish();
        },
        fail: stream.fail,
        end,
      });
      return {
        deliver(...args: Parameters<typeof data.deliver>) {
          switch (args[0].method) {
            case SHELL_EXIT:
              return exit.deliver(...args);
            case SHELL_GAP:
              return gap.deliver(...args);
            default:
              return data.deliver(...args);
          }
        },
        end,
      };
    },
  };
}

function compareDecimal(left: string, right: string) {
  return left.length - right.length || (left < right ? -1 : left === right ? 0 : 1);
}

// Project a complete page in one step, leaving the previous cursor untouched
// on malformed data. Session detail reads remain owned by this new position.
export function applySessionChange(view: SessionView, change: ViewChange): SessionView {
  const invalid = (path: string): never => {
    throw new RpcProtocolError("session change", [
      { path, detail: "Batch does not continue this view" },
    ]);
  };
  const { session } = view.info.card;
  const info = change.info ?? view.info;
  if (
    !view.cursor ||
    view.cursor !== change.previous ||
    change.cursor === view.cursor ||
    !change.cursor
  )
    invalid("previous");
  if (info.card.session.id !== session.id || info.card.session.historyId !== session.historyId)
    invalid("info");
  const drop = change.invalidate ?? [];
  if (
    (drop.includes("inputs") && !change.inputs) ||
    (drop.includes("requests") && !change.requests)
  )
    invalid("invalidate");
  const byId = new Map(
    (drop.includes("history") ? [] : view.items.items).map((item) => [item.id, item]),
  );
  const changed = new Set<string>();
  for (const id of change.invalidItems ?? []) {
    if (!byId.delete(id)) invalid("invalidItems");
    changed.add(id);
  }
  for (const item of change.items ?? []) {
    const old = byId.get(item.id);
    if (
      changed.has(item.id) ||
      item.sessionId !== session.id ||
      item.historyId !== session.historyId ||
      (old && (old.ordinal !== item.ordinal || compareDecimal(old.revision, item.revision) > 0))
    )
      invalid("items");
    byId.set(item.id, item);
    changed.add(item.id);
  }
  const items = [...byId.values()].sort((a, b) => compareDecimal(b.ordinal, a.ordinal));
  if (items.some((item, i) => items[i - 1]?.ordinal === item.ordinal)) invalid("items.ordinal");
  return {
    info,
    cursor: change.cursor,
    items:
      changed.size === 0 && !drop.includes("history") && view.items.next === change.next
        ? view.items
        : { items, ...(change.next ? { next: change.next } : {}) },
    inputs: change.inputs ?? view.inputs,
    requests: change.requests ?? view.requests,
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
      const valid =
        start.kind === "snapshot"
          ? start.view.info.card.session.id === request.sessionId
          : !!start.after && start.after === request.after;
      if (!valid) {
        throw new RpcProtocolError("session watch", [
          { path: "$", detail: "invalid initial position" },
        ]);
      }
      let position = start.kind === "snapshot" ? start.view.cursor : start.after;
      const end = (error?: Error) =>
        stream.fail(error ?? new RpcConnectionError("session subscription ended unexpectedly"));
      const changes = observeNotifications(SESSION_CHANGE, {
        async next(change, metadata) {
          const frame = metadata?.eventStream;
          if (frame && (!frame.idSet || frame.cursor !== change.cursor)) {
            stream.fail(
              new RpcProtocolError(
                "session change",
                [{ path: "$.id", detail: "must equal the committed session cursor" }],
                metadata?.requestId,
              ),
            );
            return;
          }
          if (change.info && change.info.card.session.id !== request.sessionId) {
            stream.fail(
              new RpcProtocolError(
                "session change",
                [{ path: "$.info.card.session.id", detail: "does not match the watched session" }],
                metadata?.requestId,
              ),
            );
            return;
          }
          if (change.cursor === position) return;
          if (change.previous !== position) {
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
        async next(reset) {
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

export const MAXIMUM_BUFFERED_CATALOG_EVENTS = 64;

export type CatalogEvent =
  { invalidate: Invalidation; resync?: never } | { resync: CatalogResync; invalidate?: never };

export function streamCatalog(request: WatchRuntimeRequest, signal?: AbortSignal) {
  const channel = createPushPullChannel<CatalogEvent>({
    capacity: MAXIMUM_BUFFERED_CATALOG_EVENTS,
  });
  const stream = eventStream(channel, signal);
  const topics = new Set(request.topics.map((t) => canonicalJSON(t)));
  return {
    ...stream,
    observe(start: CatalogStart) {
      if (canonicalJSON(start.topics) !== canonicalJSON(request.topics)) {
        throw new RpcProtocolError("catalog start", [
          { path: "$.topics", detail: "does not match the requested scopes" },
        ]);
      }
      const end = (error?: Error) =>
        stream.fail(error ?? new RpcConnectionError("catalog subscription ended unexpectedly"));
      const enqueue = (event: CatalogEvent) => {
        const scopes = event.invalidate ? [event.invalidate.topic] : event.resync.topics;
        const keys = new Set(scopes.map((t) => canonicalJSON(t)));
        if (
          !scopes.length ||
          keys.size !== scopes.length ||
          [...keys].some((key) => !topics.has(key)) ||
          (event.invalidate?.changedPaths && event.invalidate.topic.name !== "workspace")
        ) {
          stream.fail(
            new RpcProtocolError("catalog event", [
              { path: "$", detail: "outside the acknowledged subscription" },
            ]),
          );
          return;
        }
        if (!channel.tryPush(event))
          stream.fail(new RpcConnectionError("catalog event consumer exceeded its bounded inbox"));
      };
      const invalidate = observeNotifications(CATALOG_INVALIDATE, {
        next: (invalidate) => enqueue({ invalidate }),
        fail: stream.fail,
        end,
      });
      const resync = observeNotifications(CATALOG_RESYNC, {
        next: (resync) => enqueue({ resync }),
        fail: stream.fail,
        end,
      });
      return {
        deliver(...args: Parameters<typeof invalidate.deliver>) {
          return (args[0].method === CATALOG_RESYNC ? resync : invalidate).deliver(...args);
        },
        end,
      };
    },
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
