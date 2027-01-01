import { z } from "zod";
import { useCallback, useEffect, useRef } from "react";
import {
  failureText,
  useContextState,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { ChannelV1Input } from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { consoleOperations } from "./operations";

export type Surface = ChannelV1Input["surface"];
/** A surface of the reader's own or, with its ID, a terminal that the agent opened. */
type Shown = Pick<ChannelV1Input, "surface" | "terminal">;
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

const channelEvent = z.discriminatedUnion("type", [
  z.strictObject({ type: z.literal("ready"), resume: token.optional() }),
  z.strictObject({ type: z.literal("output"), seq: sequence, data: token }),
  z.strictObject({
    type: z.literal("screen"),
    seq: sequence,
    data: token,
    width: sequence,
    height: sequence,
  }),
  z.strictObject({ type: z.literal("exit"), exitCode: z.int() }),
  z.strictObject({
    type: z.literal("error"),
    code: z.enum([
      "invalid_packet",
      "surface_unavailable",
      "stale_document",
      "resume_denied",
      "input_denied",
      "navigation_failed",
      "navigation_timeout",
      "surface_failed",
    ]),
    message: z.string().min(1),
  }),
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
type ConsoleEvent = z.infer<typeof channelEvent>;

/**
 * Starting the surface includes launching its process. Only the first packet
 * can establish readiness, and a terminal that can be resumed needs its token.
 */
export function consoleEvents(
  isResumable: boolean,
  onStartupTimeout: () => void,
) {
  let ready = false;
  const startup = setTimeout(onStartupTimeout, 15_000);
  return {
    get ready() {
      return ready;
    },
    read(data: unknown): ConsoleEvent {
      if (typeof data !== "string") {
        throw new Error("expected a text event from the workspace console");
      }
      const value = channelEvent.parse(JSON.parse(data));
      if (value.type === "ready") {
        if (ready || Boolean(value.resume) !== isResumable) {
          throw new Error("unexpected workspace console readiness");
        }
        ready = true;
        clearTimeout(startup);
      } else if (!ready) {
        if (value.type !== "error") {
          throw new Error("workspace console has not opened");
        }
        clearTimeout(startup);
      }
      return value;
    },
    close() {
      clearTimeout(startup);
    },
  };
}

export type Input =
  | ({ type: "resize" } & Size)
  | { type: "ack"; seq: number }
  | { type: "detach" }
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

type ChannelState = {
  phase: "connecting" | "ready" | "closed" | "detached";
  error?: string;
  /** How the program of a terminal ended. */
  exitCode?: number;
  reference?: string;
};

function browserError(
  code: Extract<ConsoleEvent, { type: "error" }>["code"],
  ready: boolean,
  t: Translate,
) {
  if (!ready) return t("chromeUnavailable");
  switch (code) {
    case "navigation_failed":
      return t("pageFailed");
    case "navigation_timeout":
      return t("pageDelayed");
    case "stale_document":
      return t("pageChanged");
    default:
      return t("browserActionFailed");
  }
}

/** Tells the agent what was shared and how to read it. */
function shareText(surface: Surface, reference: string) {
  return surface === "terminal"
    ? `The user shared their live terminal in the Dock. Load workspace_console_read_terminal with search_tools if needed, then call it with terminal ${reference}.`
    : `The user shared the live Dock browser document text, including offscreen content until the page navigates or reloads. Load workspace_console_read_browser_page with search_tools if needed, then call it with reference ${reference}.`;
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

export function useConsoleChannel(
  context: WorkbenchContext,
  { surface, terminal }: Shown,
  receive: (message: ConsoleEvent) => void,
  t: Translate,
) {
  const active = useRef<AbortController | null>(null);
  const token = useRef<string | undefined>(undefined);
  const connection = useRef<WebSocket | null>(null);
  const stalled = useRef(t("stalled"));
  const onEvent = useRef(receive);
  const [state, setState] = useContextState<ChannelState>(context);
  useEffect(() => {
    stalled.current = t("stalled");
    onEvent.current = receive;
  }, [receive, t]);
  useEffect(() => () => active.current?.abort(), [context.signal]);

  const dismissError = useCallback(() => {
    setState((previous) =>
      previous?.error ? { ...previous, error: undefined } : previous,
    );
  }, [setState]);

  const send = useCallback(
    (input: Input): boolean => {
      const socket = connection.current;
      if (!socket || socket.readyState !== WebSocket.OPEN) return false;
      if (socket.bufferedAmount > 256 * 1024) {
        setState({ phase: "closed", error: stalled.current });
        active.current?.abort();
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
    [dismissError, setState],
  );

  function close() {
    token.current = undefined;
    active.current?.abort();
    active.current = null;
    setState({ phase: "closed" });
  }

  function open(size: Size, reconnect = false) {
    if (!reconnect) token.current = undefined;
    const { sessionId, workspace, project, binding } = context;
    if (!sessionId || !workspace || !binding || active.current) return;
    const attempt = new AbortController();
    active.current = attempt;
    setState({ phase: "connecting" });

    void context
      .track(async (lifetime) => {
        const signal = AbortSignal.any([lifetime, attempt.signal]);
        const address = await consoleOperations(context).query(
          "flame.workspace-console/channel.v1",
          {
            sessionId,
            directory: workspace.hostPath,
            project: project?.id ?? "",
            surface,
            terminal,
            origin: origin(),
          },
          signal,
        );
        if (signal.aborted) return;
        const socket = new WebSocket(localChannel(address.url));
        await new Promise<void>((resolve) => {
          let displayedDocument: number | undefined;
          const isResumable = surface === "terminal" && !terminal;
          const events = consoleEvents(isResumable, () => {
            if (!signal.aborted) {
              setState({ phase: "closed", error: t("unavailable") });
            }
            attempt.abort();
          });
          const closer = () => {
            if (socket.readyState === WebSocket.OPEN) {
              socket.send(JSON.stringify({ type: "stop" }));
            }
            socket.close(1000);
          };
          signal.addEventListener("abort", closer, { once: true });
          socket.onopen = () => {
            if (!signal.aborted) {
              socket.send(
                JSON.stringify({
                  type: "open",
                  ...size,
                  resume: token.current,
                }),
              );
            }
          };
          socket.onmessage = (e) => {
            if (signal.aborted) return;
            try {
              const value = events.read(e.data);
              switch (value.type) {
                case "ready":
                  connection.current = socket;
                  token.current = value.resume;
                  setState({ phase: "ready" });
                  break;
                case "snapshot":
                  if (value.document !== displayedDocument) return;
                  break;
                case "frame":
                  if (displayedDocument !== value.document) {
                    displayedDocument = value.document;
                    setState({ phase: "ready" });
                  }
                  break;
                case "shared":
                  if (
                    value.reference &&
                    surface === "browser" &&
                    (!value.document || value.document !== displayedDocument)
                  ) {
                    send({ type: "share", enabled: false });
                    return;
                  }
                  if (value.reference) {
                    const accepted = context.composer?.addReference({
                      label: t(surface),
                      text: shareText(surface, value.reference),
                    });
                    if (!accepted) {
                      send({ type: "share", enabled: false });
                      setState({
                        phase: "ready",
                        error: t("composerUnavailable"),
                      });
                      break;
                    }
                  }
                  setState((previous) => ({
                    ...previous,
                    phase: "ready",
                    reference: value.reference,
                  }));
                  break;
                case "error":
                  if (!events.ready) token.current = undefined;
                  setState((previous) => ({
                    ...previous,
                    phase: events.ready ? "ready" : "closed",
                    error:
                      surface === "browser"
                        ? browserError(value.code, events.ready, t)
                        : value.message,
                  }));
                  break;
                case "exit":
                  token.current = undefined;
                  setState({ phase: "closed", exitCode: value.exitCode });
                  break;
                // Only the terminal itself reads what it puts out.
                case "output":
                case "screen":
                  break;
                default:
                  value satisfies never;
              }
              onEvent.current(value);
            } catch (error) {
              setState({
                phase: "closed",
                error: failureText(error, t, t("unavailable")),
              });
              attempt.abort();
            }
          };
          socket.onclose = (e) => {
            events.close();
            signal.removeEventListener("abort", closer);
            if (connection.current === socket) connection.current = null;
            if (!signal.aborted) {
              setState((previous) => {
                if (token.current) return { phase: "detached" };
                if (previous?.phase === "closed") return previous;
                const isDone = e.wasClean && events.ready;
                return {
                  phase: "closed",
                  error:
                    previous?.error ?? (isDone ? undefined : t("unavailable")),
                };
              });
            }
            resolve();
          };
        });
      })
      .catch((error) => {
        if (!attempt.signal.aborted) {
          setState({
            phase: "closed",
            error: failureText(error, t, t("unavailable")),
          });
        }
      })
      .finally(() => {
        if (active.current === attempt) active.current = null;
      });
  }

  return { state, open, close, send, dismissError };
}
