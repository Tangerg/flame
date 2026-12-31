import { HTTP_ENDPOINTS } from "@flame/runtime-client/wire";
import { requireRuntimeEndpoint } from "../endpoint";

// How far a stream may run ahead of its reader.
const WINDOW_BYTES = 1024 * 1024;

interface StreamRequest {
  headers: Record<string, string>;
  body: string;
  signal: AbortSignal;
}

type Received =
  | { type: "response"; stream: number; status: number; headers: Record<string, string> }
  | { type: "end"; stream: number };

interface SocketStream {
  start(): void;
  respond(init: ResponseInit): void;
  receive(chunk: Uint8Array<ArrayBuffer>): void;
  end(): void;
  fail(error: unknown): void;
}

export interface StreamSocket {
  /** Answers like the fetch it stands in for. */
  open(request: StreamRequest): Promise<Response>;
  close(): void;
}

function connect(url: string, closed: () => void): StreamSocket {
  const streams = new Map<number, SocketStream>();
  const socket = new WebSocket(url);
  socket.binaryType = "arraybuffer";
  let last = 0;
  const send = (control: object, body = "") => {
    if (socket.readyState === WebSocket.OPEN) socket.send(`${JSON.stringify(control)}\n${body}`);
  };

  socket.addEventListener("open", () => {
    for (const stream of streams.values()) {
      stream.start();
    }
  });
  socket.addEventListener("message", ({ data }: MessageEvent<string | ArrayBuffer>) => {
    if (typeof data !== "string") {
      streams.get(new DataView(data).getUint32(0))?.receive(new Uint8Array(data, 4));
      return;
    }
    const control = JSON.parse(data) as Received;
    const stream = streams.get(control.stream);
    if (control.type === "response") {
      stream?.respond(control);
    } else {
      stream?.end();
    }
  });
  socket.addEventListener("close", () => {
    closed();
    const error = new TypeError("The Runtime's stream socket closed");
    for (const stream of streams.values()) {
      stream.fail(error);
    }
  });

  return {
    open({ headers, body, signal }) {
      const response = Promise.withResolvers<Response>();
      const id = (last += 1);
      let source: ReadableStreamDefaultController<Uint8Array<ArrayBuffer>> | undefined;
      let expected = WINDOW_BYTES;
      function leave() {
        signal.removeEventListener("abort", abort);
        return streams.delete(id);
      }
      const stream: SocketStream = {
        start: () => send({ type: "open", stream: id, window: expected, headers }, body),
        respond(init) {
          const content = new ReadableStream<Uint8Array<ArrayBuffer>>(
            {
              start: (controller) => {
                source = controller;
              },
              // What the reader has taken makes room for as much again.
              pull({ desiredSize }) {
                const taken = desiredSize! - expected;
                if (taken < WINDOW_BYTES / 2) return;
                expected += taken;
                send({ type: "window", stream: id, window: taken });
              },
              cancel() {
                if (leave()) send({ type: "cancel", stream: id });
              },
            },
            new ByteLengthQueuingStrategy({ highWaterMark: WINDOW_BYTES }),
          );
          response.resolve(new Response(content, init));
        },
        receive(chunk) {
          expected -= chunk.byteLength;
          source?.enqueue(chunk);
        },
        end() {
          leave();
          source?.close();
        },
        fail(error) {
          leave();
          response.reject(error);
          source?.error(error);
        },
      };
      function abort() {
        stream.fail(signal.reason);
        send({ type: "cancel", stream: id });
      }
      if (signal.aborted) {
        response.reject(signal.reason);
        return response.promise;
      }
      signal.addEventListener("abort", abort, { once: true });
      streams.set(id, stream);
      stream.start();
      return response.promise;
    },
    close: () => socket.close(),
  };
}

/**
 * A browser opens at most six HTTP/1.1 connections to one host and every open
 * stream keeps one of them. Transports to the same Runtime share this socket.
 */
export function createStreamSocket(baseUrl: string): StreamSocket {
  const url = requireRuntimeEndpoint(baseUrl).replace(/^http/u, "ws") + HTTP_ENDPOINTS.streams.path;
  let connection: StreamSocket | undefined;
  let closed = false;
  return {
    open(request) {
      if (closed) return Promise.reject(new Error("The Runtime stream socket is closed"));
      if (!connection) {
        const opened = connect(url, () => {
          if (connection === opened) connection = undefined;
        });
        connection = opened;
      }
      return connection.open(request);
    },
    close() {
      closed = true;
      connection?.close();
    },
  };
}
