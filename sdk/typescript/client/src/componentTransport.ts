import { isWireStreamingMethodName } from "@flame/runtime-client/methods";
import { RpcConnectionError } from "./errors";
import type { Transport } from "./transport";

const RETRY_BASE_MS = 250;
const RETRY_CAP_MS = 2_000;

/** Waits for the next attempt after this many in a row that lost their connection. */
export function reconnectPause(failures: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const done = () => {
      clearTimeout(timer);
      signal?.removeEventListener("abort", done);
      resolve();
    };
    const timer = setTimeout(done, Math.min(RETRY_BASE_MS * 2 ** failures, RETRY_CAP_MS));
    signal?.addEventListener("abort", done, { once: true });
  });
}

async function answered<T>(ask: () => Promise<T>, signal?: AbortSignal): Promise<T> {
  for (let failures = 0; ; failures++) {
    try {
      return await ask();
    } catch (error) {
      if (!(error instanceof RpcConnectionError) || signal?.aborted) throw error;
      await reconnectPause(failures, signal);
    }
  }
}

/**
 * The window says once that the Runtime is away. What a component reads meanwhile has not failed,
 * it is still unanswered. A command keeps its own record, and an observer starts over by itself.
 */
export function componentTransport(transport: Transport): Transport {
  const { content } = transport;
  return {
    recv: () => transport.recv(),
    close: () => transport.close(),
    send: (request, signal, options) => {
      const send = () => transport.send(request, signal, options);
      const read = !options?.command && !isWireStreamingMethodName(request.method);
      return read ? answered(send, signal) : send();
    },
    content: {
      stage: (upload, signal, beforeDispatch) => content.stage(upload, signal, beforeDispatch),
      read: (source, signal, scope) => answered(() => content.read(source, signal, scope), signal),
    },
    get needsDiscovery() {
      return transport.needsDiscovery;
    },
  };
}
