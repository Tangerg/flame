import { useCallback, useEffect, useRef } from "react";
import {
  bindOperations,
  failureText,
  useContextState,
  type ComponentContext,
} from "@flame/component-sdk";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";

export type Surface = "terminal" | "browser";
type Size = { width: number; height: number; scale?: number };
export type Frame = Size & {
  type: "frame";
  document: number;
  data: string;
  url?: string;
  title?: string;
  back?: boolean;
  forward?: boolean;
};

type ConsoleEvent =
  | { type: "ready"; resume?: string }
  | { type: "output"; data: string; seq: number }
  | { type: "exit" | "error"; message?: string }
  | { type: "shared"; reference?: string; document?: number }
  | {
      type: "snapshot";
      scope: "inspect" | "selection" | "diagnostics";
      document: number;
      url: string;
      title?: string;
      data?: string;
    }
  | Frame;

export type Input =
  | { type: "open" | "resize"; width: number; height: number; resume?: string }
  | { type: "ack"; seq: number }
  | { type: "detach" }
  | { type: "input" | "text"; data: string; document?: number }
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
  reference?: string;
};

function localChannel(value: string): URL {
  const url = new URL(value);
  if (
    url.protocol !== "ws:" ||
    url.hostname !== "127.0.0.1" ||
    !url.port ||
    !/^\/workspace\/[A-Z2-7]+$/.test(url.pathname) ||
    url.username ||
    url.password ||
    url.search ||
    url.hash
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
  context: ComponentContext,
  surface: Surface,
  receive: (message: ConsoleEvent) => void,
  labels: {
    unavailable: string;
    stalled: string;
    share: string;
    composerUnavailable: string;
  },
) {
  const active = useRef<AbortController | null>(null);
  const token = useRef<string | undefined>(undefined);
  const connection = useRef<WebSocket | null>(null);
  const stalled = useRef(labels.stalled);
  const onEvent = useRef(receive);
  const [state, setState] = useContextState<ChannelState>(context);
  useEffect(() => {
    stalled.current = labels.stalled;
    onEvent.current = receive;
  }, [receive, labels.stalled]);
  useEffect(() => () => active.current?.abort(), [context.signal]);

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
      return true;
    },
    [setState],
  );

  const close = () => {
    token.current = undefined;
    active.current?.abort();
    active.current = null;
    setState({ phase: "closed" });
  };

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
        const ops = bindOperations<MethodInputs, MethodOutputs>(
          context,
          CAPABILITY_JSON,
          { scope: "installation", reference: binding.installationId },
        );
        const address = await ops.query(
          "flame.workspace-console/channel.v1",
          {
            sessionId,
            directory: workspace.ref.path,
            project: project?.id ?? "",
            surface,
            origin: origin(),
          },
          signal,
        );
        if (signal.aborted) return;
        const socket = new WebSocket(localChannel(address.url));
        connection.current = socket;
        await new Promise<void>((resolve) => {
          let ready = false;
          let sharedDocument: number | undefined;
          const timer = setTimeout(() => {
            if (!signal.aborted)
              setState({ phase: "closed", error: labels.unavailable });
            attempt.abort();
          }, 15_000);
          const closer = () => {
            if (socket.readyState === WebSocket.OPEN)
              socket.send(JSON.stringify({ type: "stop" }));
            socket.close(1000);
          };
          signal.addEventListener("abort", closer, { once: true });
          socket.onopen = () => {
            if (!signal.aborted)
              send({ type: "open", ...size, resume: token.current });
          };
          socket.onmessage = (e) => {
            if (signal.aborted) return;
            try {
              const value = JSON.parse(String(e.data)) as ConsoleEvent;
              switch (value.type) {
                case "ready":
                  ready = true;
                  token.current = value.resume;
                  clearTimeout(timer);
                  setState({ phase: "ready" });
                  break;
                case "frame":
                  if (sharedDocument && sharedDocument !== value.document) {
                    sharedDocument = undefined;
                    setState((previous) => ({
                      ...previous,
                      phase: "ready",
                      reference: undefined,
                    }));
                  }
                  break;
                case "shared":
                  sharedDocument = value.reference ? value.document : undefined;
                  if (value.reference) {
                    const tool =
                      surface === "terminal"
                        ? "read_terminal"
                        : "read_browser_page";
                    const accepted = context.composer?.addReference({
                      label: labels.share,
                      text:
                        "The user shared the live Dock " +
                        (surface === "terminal"
                          ? "terminal's recent raw output, including overwritten text"
                          : "browser document text, including offscreen content until the page navigates or reloads") +
                        ". Load workspace_console_" +
                        tool +
                        " with search_tools if needed, then call it with reference " +
                        value.reference +
                        ".",
                    });
                    if (!accepted) {
                      send({ type: "share", enabled: false });
                      setState({
                        phase: "ready",
                        error: labels.composerUnavailable,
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
                  if (!ready) token.current = undefined;
                  setState((previous) => ({
                    ...previous,
                    phase: ready ? "ready" : "closed",
                    error: value.message ?? labels.unavailable,
                  }));
                  break;
                case "exit":
                  token.current = undefined;
                  setState({ phase: "closed", error: value.message });
                  break;
              }
              onEvent.current(value);
            } catch (error) {
              setState({
                phase: "closed",
                error: failureText(error, labels.unavailable),
              });
              attempt.abort();
            }
          };
          socket.onclose = (e) => {
            clearTimeout(timer);
            signal.removeEventListener("abort", closer);
            if (connection.current === socket) connection.current = null;
            if (!signal.aborted) {
              setState((previous) =>
                token.current
                  ? { phase: "detached" }
                  : {
                      phase: "closed",
                      error:
                        previous?.error ??
                        (previous?.phase === "closed" || (e.wasClean && ready)
                          ? undefined
                          : labels.unavailable),
                    },
              );
            }
            resolve();
          };
        });
      })
      .catch((error) => {
        if (!attempt.signal.aborted) {
          setState({
            phase: "closed",
            error: failureText(error, labels.unavailable),
          });
        }
      })
      .finally(() => {
        if (active.current === attempt) active.current = null;
      });
  }

  return { state, open, close, send };
}
