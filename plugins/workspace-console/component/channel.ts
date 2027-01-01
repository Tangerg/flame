import { z } from "zod";
import { useCallback, useEffect, useRef } from "react";
import {
  failureText,
  useContextState,
  type ComposerReference,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { consoleOperations } from "./operations";

/** How long a shell or a browser may take to start. */
const STARTUP_MS = 15_000;

export type Size = { width: number; height: number };

const sequence = z.int().positive();
const token = z.string().min(1);
const frame = z.strictObject({
  type: z.literal("frame"),
  document: sequence,
  data: token,
  width: sequence,
  height: sequence,
  scale: z.number().positive().optional(),
  url: z.string().optional(),
  title: z.string().optional(),
  back: z.boolean().optional(),
  forward: z.boolean().optional(),
  unreachable: z.boolean().optional(),
});
export type Frame = z.infer<typeof frame>;

const output = z.strictObject({
  type: z.literal("output"),
  seq: sequence,
  data: token.optional(),
  width: sequence,
  height: sequence,
  start: z.literal(true).optional(),
});
/** What a program wrote, for a terminal of the size that it had then. */
export type Output = z.infer<typeof output>;

const problem = z.strictObject({
  type: z.literal("error"),
  code: z.enum([
    "invalid_packet",
    "surface_unavailable",
    "stale_document",
    "input_denied",
    "navigation_failed",
    "navigation_timeout",
    "surface_failed",
  ]),
  message: z.string().min(1),
});
export type Problem = z.infer<typeof problem>;

const consoleEvent = z.discriminatedUnion("type", [
  z.strictObject({ type: z.literal("ready") }),
  output,
  z.strictObject({ type: z.literal("exit"), exitCode: z.int() }),
  problem,
  z.strictObject({
    type: z.literal("shared"),
    reference: token.optional(),
    document: sequence.optional(),
  }),
  z.strictObject({
    type: z.literal("snapshot"),
    scope: z.enum(["inspect", "selection", "diagnostics"]),
    document: sequence,
    url: z.string(),
    title: z.string().optional(),
    data: z.string().optional(),
  }),
  frame,
]);
export type ConsoleEvent = z.infer<typeof consoleEvent>;

export function readEvent(data: unknown): ConsoleEvent {
  if (typeof data !== "string") {
    throw new Error("expected a text event from the workspace console");
  }
  return consoleEvent.parse(JSON.parse(data));
}

export type Input =
  | ({ type: "resize" } & Size)
  | { type: "ack"; seq: number }
  | { type: "input"; data: string }
  | { type: "text"; data: string; document: number }
  | { type: "navigate"; url: string }
  | {
      type: "key";
      key: string;
      data: string;
      modifiers: number;
      document: number;
    }
  | {
      type: "move" | "down" | "up";
      width: number;
      height: number;
      button?: number;
      document: number;
      x: number;
      y: number;
      modifiers: number;
      buttons: number;
      count: number;
    }
  | {
      type: "inspect";
      width: number;
      height: number;
      document: number;
      x: number;
      y: number;
    }
  | { type: "selection" | "diagnostics"; document: number }
  | {
      type: "scroll";
      width: number;
      height: number;
      document: number;
      x: number;
      y: number;
      dx: number;
      dy: number;
      modifiers: number;
    }
  | { type: "share" | "watch"; enabled: boolean; document?: number }
  | { type: "reload" | "back" | "forward" };

export type Send = (input: Input) => boolean;

type ChannelState = {
  phase: "connecting" | "ready" | "closed";
  error?: string;
  /** How the program of a terminal ended. */
  exitCode?: number;
  /** The name under which the agent reads what is shared. */
  reference?: string;
};

/** What a view shows through its channel. */
export interface Surface {
  /** The terminal to show. Without one, the channel opens a browser. */
  terminal?: string;
  /** What the reader has to know of a problem. */
  explain(problem: Problem, isReady: boolean): string;
  /** Tells the agent what is shared and how to read it. */
  refer(name: string): ComposerReference;
  /** What is sent with answer reaches only who sent the event. */
  receive(event: ConsoleEvent, answer: Send): void;
}

function localChannel(value: string): URL {
  const url = new URL(value);
  if (
    value !== url.href ||
    value.includes("?") ||
    value.includes("#") ||
    url.protocol !== "ws:" ||
    url.hostname !== "127.0.0.1" ||
    !url.port ||
    !/^\/workspace\/[A-Z2-7]+$/.test(url.pathname) ||
    url.username ||
    url.password
  ) {
    throw new Error("Invalid local workspace channel");
  }
  return url;
}

function origin() {
  return location.protocol === "wails:"
    ? "wails://" + location.host
    : location.origin;
}

/** Shows what is behind the socket until one of both sides ends it. */
async function converse(
  socket: WebSocket,
  size: Size,
  signal: AbortSignal,
  heard: (event: ConsoleEvent) => void,
) {
  const { promise, resolve, reject } = Promise.withResolvers<void>();
  const leave = () => socket.close(1000);
  const startup = setTimeout(
    () => reject(new Error("the workspace console does not answer")),
    STARTUP_MS,
  );
  signal.addEventListener("abort", leave, { once: true });
  socket.onopen = () => {
    socket.send(JSON.stringify({ type: "open", ...size }));
  };
  socket.onmessage = ({ data }) => {
    clearTimeout(startup);
    if (signal.aborted) return;
    try {
      heard(readEvent(data));
    } catch (error) {
      reject(error);
      throw error;
    }
  };
  socket.onclose = ({ wasClean }) => {
    if (wasClean) {
      resolve();
    } else {
      reject(new Error("the connection to the workspace console was lost"));
    }
  };
  try {
    await promise;
  } finally {
    clearTimeout(startup);
    signal.removeEventListener("abort", leave);
    leave();
  }
}

export function useConsoleChannel(
  context: WorkbenchContext,
  surface: Surface,
  t: Translate,
) {
  const active = useRef<AbortController | null>(null);
  const connection = useRef<WebSocket | null>(null);
  const latest = useRef({ surface, t });
  const [state, setState] = useContextState<ChannelState>(context);
  useEffect(() => {
    latest.current = { surface, t };
  });

  const leave = useCallback(() => {
    active.current?.abort();
    active.current = null;
  }, []);
  useEffect(() => leave, [context.signal, leave]);

  const dismissError = useCallback(() => {
    setState((previous) =>
      previous?.error ? { ...previous, error: undefined } : previous,
    );
  }, [setState]);

  const send: Send = useCallback(
    (input) => {
      const socket = connection.current;
      if (!socket || socket.readyState !== WebSocket.OPEN) return false;
      if (socket.bufferedAmount > 256 * 1024) {
        setState({ phase: "closed", error: latest.current.t("stalled") });
        leave();
        return false;
      }
      socket.send(JSON.stringify(input));
      if (
        input.type === "navigate" ||
        input.type === "reload" ||
        input.type === "back" ||
        input.type === "forward"
      ) {
        dismissError();
      }
      return true;
    },
    [dismissError, leave, setState],
  );

  function close() {
    leave();
    setState({ phase: "closed" });
  }

  function open(size: Size) {
    const { sessionId, workspace, project, binding } = context;
    if (!sessionId || !workspace || !binding || active.current) return;
    const attempt = new AbortController();
    active.current = attempt;
    let isReady = false;
    let document: number | undefined;
    setState({ phase: "connecting" });

    function take(event: ConsoleEvent, answer: Send) {
      const { surface, t } = latest.current;
      switch (event.type) {
        case "ready":
          isReady = true;
          setState({ phase: "ready" });
          break;
        case "snapshot":
          if (event.document !== document) return;
          break;
        case "frame":
          if (event.document !== document) {
            document = event.document;
            setState({ phase: "ready" });
          }
          break;
        case "shared": {
          const { reference } = event;
          if (reference && event.document !== document) {
            answer({ type: "share", enabled: false });
            return;
          }
          if (
            reference &&
            !context.composer?.addReference(surface.refer(reference))
          ) {
            answer({ type: "share", enabled: false });
            setState({ phase: "ready", error: t("composerUnavailable") });
            break;
          }
          setState((previous) => ({ ...previous, phase: "ready", reference }));
          break;
        }
        case "error": {
          const error = surface.explain(event, isReady);
          setState((previous) => ({
            ...previous,
            phase: isReady ? "ready" : "closed",
            error,
          }));
          break;
        }
        case "exit":
          setState({ phase: "closed", exitCode: event.exitCode });
          break;
        // Only the terminal itself reads what it puts out.
        case "output":
          break;
        default:
          event satisfies never;
      }
      surface.receive(event, answer);
    }

    void context
      .track(async (lifetime) => {
        const signal = AbortSignal.any([lifetime, attempt.signal]);
        const address = await consoleOperations(context).query(
          "flame.workspace-console/channel.v1",
          {
            sessionId,
            directory: workspace.hostPath,
            project: project?.id ?? "",
            terminal: surface.terminal,
            origin: origin(),
          },
          signal,
        );
        if (signal.aborted) return;
        const socket = new WebSocket(localChannel(address.url));
        connection.current = socket;
        const answer: Send = (input) =>
          connection.current === socket && send(input);
        return converse(socket, size, signal, (event) =>
          take(event, answer),
        ).then(
          () => undefined,
          () => t(isReady ? "lost" : "unavailable"),
        );
      })
      .catch((error: unknown) => failureText(error, t))
      .then((error) => {
        if (attempt.signal.aborted) return;
        active.current = null;
        setState((previous) =>
          previous?.phase === "closed"
            ? previous
            : { phase: "closed", error: previous?.error ?? error },
        );
      });
  }

  return { state, open, close, send, dismissError };
}
