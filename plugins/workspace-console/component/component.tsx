import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import terminalCSS from "@xterm/xterm/css/xterm.css?raw";
import { Folder } from "@flame/icons/react";
import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import { Button, Icon, Input, ToggleButton, useContentVisible } from "@flame/ui";
import { color, layout, radius, space, surface, weight } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { type Frame, useConsoleChannel } from "./channel";

const en = {
  terminal: "Terminal",
  browser: "Browser",
  choose: "Open a session with a workspace to use this view.",
  openTerminal: "Open terminal",
  openBrowser: "Open browser",
  opening: "Connecting…",
  close: "Stop",
  share: "Share with AI",
  unshare: "Stop sharing",
  shared: "Shared with AI",
  unavailable: "Could not connect to the local workspace console.",
  stalled:
    "The connection stopped reading input. Open a new session in this pane.",
  composerUnavailable: "The session composer is unavailable.",
  address: "Page address",
  go: "Go",
  back: "Back",
  forward: "Forward",
  reload: "Reload",
  enterAddress: "Enter a website or a local development address.",
  preview: "Current browser viewport",
} as const;
const zh: Record<keyof typeof en, string> = {
  terminal: "终端",
  browser: "浏览器",
  choose: "打开有工作区的会话后使用此视图。",
  openTerminal: "打开终端",
  openBrowser: "打开浏览器",
  opening: "正在连接…",
  close: "停止",
  share: "与 AI 共享",
  unshare: "停止共享",
  shared: "已与 AI 共享",
  unavailable: "无法连接本机的工作区控制台。",
  stalled: "连接已停止接收输入。请重新打开此面板的会话。",
  composerUnavailable: "当前会话的输入框不可用。",
  address: "网页地址",
  go: "打开",
  back: "后退",
  forward: "前进",
  reload: "刷新",
  enterAddress: "输入网站或本地开发地址。",
  preview: "当前浏览器画面",
};
const zhTW: Record<keyof typeof en, string> = {
  terminal: "終端機",
  browser: "瀏覽器",
  choose: "開啟有工作區的對話後使用此檢視。",
  openTerminal: "開啟終端機",
  openBrowser: "開啟瀏覽器",
  opening: "正在連線…",
  close: "停止",
  share: "與 AI 分享",
  unshare: "停止分享",
  shared: "已與 AI 分享",
  unavailable: "無法連線至本機的工作區主控台。",
  stalled: "連線已停止接收輸入。請重新開啟此面板的連線。",
  composerUnavailable: "目前對話的輸入框無法使用。",
  address: "網頁位址",
  go: "開啟",
  back: "上一頁",
  forward: "下一頁",
  reload: "重新整理",
  enterAddress: "輸入網站或本機開發位址。",
  preview: "目前的瀏覽器畫面",
};
const catalogs = { en, zh, "zh-TW": zhTW };

const styles = {
  pane: {
    height: "100%",
    minHeight: 0,
    display: "flex",
    flexDirection: "column",
    gap: layout.contentGap,
    padding: layout.compactGutter,
  },
  toolbar: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s2,
  },
  directory: {
    display: "flex",
    alignItems: "center",
    gap: space.s1_5,
    flex: "1 1 10ch",
    minWidth: 0,
    fontWeight: weight.medium,
  },
  directoryName: {
    minWidth: 0,
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  terminal: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "hidden",
    borderRadius: radius.sm,
    backgroundColor: surface.canvas,
    color: color.foreground,
  },
  address: {
    flex: "1 1 18ch",
    minWidth: 0,
    display: "flex",
    alignItems: "center",
    gap: space.s2,
  },
  addressField: { flex: "1 1 auto", minWidth: 0 },
  screen: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "hidden",
    display: "grid",
    placeItems: "center",
    borderRadius: radius.sm,
    backgroundColor: surface.canvas,
  },
  image: {
    display: "block",
    width: "100%",
    height: "100%",
    minHeight: 0,
    objectFit: "contain",
    userSelect: "none",
  },
  error: { overflowWrap: "anywhere", margin: 0 },
} satisfies Record<string, CSSProperties>;

export function TerminalView(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  if (!context.sessionId || !context.workspace) return <p>{t("choose")}</p>;
  const path = context.workspace.ref.path;
  return <TerminalPane key={path} {...props} path={path} />;
}

function TerminalPane({ context, locale, path }: PluginComponentProps & { path: string }) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const holder = useRef<HTMLDivElement>(null);
  const terminal = useRef<Terminal | null>(null);
  const fit = useRef<FitAddon | null>(null);
  const lastSize = useRef<string>("");
  const labels = {
    unavailable: t("unavailable"),
    stalled: t("stalled"),
    share: t("terminal"),
    composerUnavailable: t("composerUnavailable"),
  };
  const { state, send, open, close } = useConsoleChannel(
    context,
    "terminal",
    (message) => {
      if (message.type === "ready" && visible) terminal.current?.focus();
      if (message.type === "output") {
        terminal.current?.write(
          Uint8Array.from(atob(message.data), (byte) => byte.charCodeAt(0)),
        );
      }
    },
    labels,
  );
  const ready = state?.phase === "ready";

  useEffect(() => {
    const element = holder.current;
    if (!element) return;
    const color = getComputedStyle(element);
    const screen = new Terminal({
      cursorBlink: true,
      scrollback: 2500,
      screenReaderMode: true,
      theme: {
        background: color.backgroundColor,
        foreground: color.color,
        cursor: color.color,
      },
    });
    const addon = new FitAddon();
    screen.loadAddon(addon);
    screen.open(element);
    const input = screen.onData((data) => send({ type: "input", data }));
    terminal.current = screen;
    fit.current = addon;
    return () => {
      input.dispose();
      screen.dispose();
      terminal.current = null;
      fit.current = null;
    };
  }, [send]);
  useEffect(() => {
    const element = holder.current;
    if (!element || !visible) return;
    const resize = () => {
      const screen = terminal.current;
      const addon = fit.current;
      const size = addon?.proposeDimensions();
      // The Dock can briefly lay out a retained pane at its collapsed width.
      // Resizing to the addon's minimum would reflow the live terminal buffer.
      if (!screen || !addon || !size || size.cols <= 2 || size.rows <= 1)
        return;
      addon.fit();
      if (!ready) return;
      const signature = String(screen.cols) + "x" + String(screen.rows);
      if (
        lastSize.current !== signature &&
        send({ type: "resize", width: screen.cols, height: screen.rows })
      )
        lastSize.current = signature;
    };
    const observer = new ResizeObserver(resize);
    observer.observe(element);
    return () => observer.disconnect();
  }, [visible, ready, send]);

  return (
    <section aria-label={t("terminal")} style={styles.pane}>
      <style>{terminalCSS}</style>
      <div style={styles.toolbar}>
        <span title={path} style={styles.directory}>
          <Icon glyph={Folder} size="sm" style={{ flexShrink: 0 }} />
          <bdi style={styles.directoryName}>{workspaceLabels([path]).get(path) ?? path}</bdi>
        </span>
        {ready ? (
          <>
            <ShareButton
              reference={state.reference}
              toggle={() => send({ type: "share", enabled: !state.reference })}
              t={t}
              supported={!!context.composer}
            />
            <Button size="sm" variant="ghost" onClick={close}>
              {t("close")}
            </Button>
          </>
        ) : (
          <Button
            size="sm"
            variant="tertiary"
            disabled={state?.phase === "connecting"}
            onClick={() => {
              const screen = terminal.current;
              if (!screen) return;
              fit.current?.fit();
              screen.reset();
              lastSize.current =
                String(screen.cols) + "x" + String(screen.rows);
              open({ width: screen.cols, height: screen.rows });
            }}
          >
            {state?.phase === "connecting" ? t("opening") : t("openTerminal")}
          </Button>
        )}
      </div>
      {state?.error && (
        <p role="alert" style={styles.error}>
          {state.error}
        </p>
      )}
      <div ref={holder} style={styles.terminal} />
    </section>
  );
}

export function BrowserView(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  if (!context.sessionId || !context.workspace) return <p>{t("choose")}</p>;
  return <BrowserPane key={context.workspace.ref.path} {...props} />;
}

function BrowserPane({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const viewport = useRef<HTMLDivElement>(null);
  const address = useRef<HTMLInputElement>(null);
  const [draft, setDraft] = useState<string | null>(null);
  const [frame, setFrame] = useState<Frame>();
  const waiting = useRef(false);
  const labels = {
    unavailable: t("unavailable"),
    stalled: t("stalled"),
    share: t("browser"),
    composerUnavailable: t("composerUnavailable"),
  };
  const { state, send, open, close } = useConsoleChannel(
    context,
    "browser",
    (message) => {
      if (message.type === "frame") setFrame(message);
      if (message.type === "frame" || message.type === "error")
        waiting.current = false;
    },
    labels,
  );
  const ready = state?.phase === "ready";
  const url = draft ?? (frame?.url === "about:blank" ? "" : (frame?.url ?? ""));

  useEffect(() => {
    const element = viewport.current;
    if (!ready || !element || !visible) return;
    const update = () => {
      if (!waiting.current && send({ type: "frame" })) waiting.current = true;
    };
    const resize = new ResizeObserver(() => {
      const size = viewportSize(element);
      if (size) send({ type: "resize", ...size });
    });
    resize.observe(element);
    update();
    const clock = setInterval(update, 180);
    return () => {
      resize.disconnect();
      clearInterval(clock);
    };
  }, [ready, visible, send]);

  const pointer = (
    event: { clientX: number; clientY: number },
    element: HTMLDivElement,
  ) => {
    if (!frame || !ready) return null;
    const rect = element.getBoundingClientRect();
    const scale = Math.min(
      rect.width / frame.width,
      rect.height / frame.height,
    );
    if (scale <= 0) return null;
    const x =
      (event.clientX - rect.left - (rect.width - frame.width * scale) / 2) /
      scale;
    const y =
      (event.clientY - rect.top - (rect.height - frame.height * scale) / 2) /
      scale;
    return x >= 0 && y >= 0 && x < frame.width && y < frame.height
      ? { x, y }
      : null;
  };

  return (
    <section aria-label={t("browser")} style={styles.pane}>
      <div style={styles.toolbar}>
        {!ready ? (
          <Button
            size="sm"
            variant="ghost"
            disabled={state?.phase === "connecting"}
            onClick={() => {
              const size = viewport.current && viewportSize(viewport.current);
              if (!size) return;
              setFrame(undefined);
              setDraft(null);
              waiting.current = false;
              open(size);
            }}
          >
            {state?.phase === "connecting" ? t("opening") : t("openBrowser")}
          </Button>
        ) : (
          <>
            <Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("back")}
              disabled={!frame?.back}
              onClick={() => send({ type: "back" })}
            >
              ←
            </Button>
            <Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("forward")}
              disabled={!frame?.forward}
              onClick={() => send({ type: "forward" })}
            >
              →
            </Button>
            <Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("reload")}
              onClick={() => send({ type: "reload" })}
            >
              ↻
            </Button>
            <form
              style={styles.address}
              onSubmit={(event) => {
                event.preventDefault();
                const value = url.trim();
                if (!value) return;
                const prefix =
                  /^(?:localhost|127\.0\.0\.1|\[::1\])(?::\d+)?(?:\/|$)/i.test(
                    value,
                  )
                    ? "http://"
                    : "https://";
                if (
                  send({
                    type: "navigate",
                    url: value.includes("://") ? value : prefix + value,
                  })
                )
                  setDraft(null);
              }}
            >
              <div style={styles.addressField}>
                <Input
                  ref={address}
                  fullWidth
                  aria-label={t("address")}
                  placeholder={t("address")}
                  inputMode="url"
                  autoComplete="off"
                  value={url}
                  onChange={(event) => setDraft(event.target.value)}
                />
              </div>
              <Button
                type="submit"
                size="sm"
                variant="ghost"
                disabled={!url.trim()}
              >
                {t("go")}
              </Button>
            </form>
            <ShareButton
              reference={state.reference}
              toggle={() => send({ type: "share", enabled: !state.reference })}
              t={t}
              supported={!!context.composer}
            />
            <Button size="sm" variant="ghost" onClick={close}>
              {t("close")}
            </Button>
          </>
        )}
      </div>
      {state?.error && (
        <p role="alert" style={styles.error}>
          {state.error}
        </p>
      )}
      <div
        ref={viewport}
        style={styles.screen}
        role={ready ? "application" : undefined}
        aria-label={ready ? t("preview") : undefined}
        tabIndex={ready ? 0 : undefined}
        onClick={(event) => {
          const position = pointer(event, event.currentTarget);
          if (!position || event.button !== 0) return;
          event.currentTarget.focus();
          send({ type: "click", ...position, modifiers: modifiers(event) });
        }}
        onWheel={(event) => {
          const position = pointer(event, event.currentTarget);
          if (!position) return;
          const scale =
            event.deltaMode === 1
              ? 16
              : event.deltaMode === 2
                ? (frame?.height ?? 1)
                : 1;
          send({
            type: "scroll",
            ...position,
            dx: event.deltaX * scale,
            dy: event.deltaY * scale,
            modifiers: modifiers(event),
          });
        }}
        onKeyDown={(event) => {
          if (!ready || event.nativeEvent.isComposing || event.key === "Tab")
            return;
          if (event.key === "Escape") {
            event.preventDefault();
            address.current?.focus();
            return;
          }
          if (
            event.metaKey ||
            event.ctrlKey ||
            ["Meta", "Control", "Alt", "Shift"].includes(event.key)
          )
            return;
          event.preventDefault();
          send({
            type: "key",
            key: event.key,
            data: event.code,
            modifiers: modifiers(event),
          });
        }}
        onPaste={(event) => {
          if (!ready) return;
          event.preventDefault();
          send({
            type: "text",
            data: event.clipboardData.getData("text/plain").slice(0, 16000),
          });
        }}
      >
        {frame?.url && frame.url !== "about:blank" ? (
          <img
            src={"data:image/jpeg;base64," + frame.data}
            alt={frame.title || t("preview")}
            draggable={false}
            style={styles.image}
          />
        ) : ready ? (
          <p>{t("enterAddress")}</p>
        ) : null}
      </div>
    </section>
  );
}

function ShareButton({
  reference,
  toggle,
  t,
  supported,
}: {
  reference: string | undefined;
  toggle: () => void;
  t: ReturnType<typeof useTranslator>;
  supported: boolean;
}) {
  if (!supported) return null;
  return (
    <ToggleButton
      size="sm"
      variant="ghost"
      pressed={!!reference}
      onPressedChange={toggle}
      aria-label={reference ? t("unshare") : t("share")}
    >
      {reference ? t("shared") : t("share")}
    </ToggleButton>
  );
}

function viewportSize(element: HTMLElement) {
  const { clientWidth: width, clientHeight: height } = element;
  return width > 0 && height > 0 ? { width, height } : null;
}

function modifiers(event: {
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
}) {
  return (
    Number(event.altKey) |
    (Number(event.ctrlKey) << 1) |
    (Number(event.metaKey) << 2) |
    (Number(event.shiftKey) << 3)
  );
}
