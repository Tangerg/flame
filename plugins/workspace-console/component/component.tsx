import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Terminal } from "@xterm/xterm";
import { SearchAddon } from "@xterm/addon-search";
import { integrate, screenText, type CommandResult } from "./terminal-screen";
import { FitAddon } from "@xterm/addon-fit";
import terminalCSS from "@xterm/xterm/css/xterm.css?raw";
import { Folder } from "@flame/icons/react";
import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import {
  Button,
  Icon,
  Input,
  ToggleButton,
  useContentVisible,
} from "@flame/ui";
import {
  color,
  layout,
  radius,
  space,
  surface,
  weight,
} from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { type Frame, useConsoleChannel } from "./channel";

const en = {
  newTerminal: "New terminal",
  rename: "Rename",
  remove: "Close tab",
  split: "Split",
  single: "Single pane",
  find: "Find",
  previous: "Previous",
  next: "Next",
  attach: "Add to message",
  selection: "Selection",
  screen: "Viewport",
  command: "Last command",
  status: "Exit",
  raw: "Share live output",
  detach: "Detach",
  reconnect: "Reconnect",
  detached: "Reconnect within one minute to keep this process.",
  cancel: "Cancel",
  added: "Added to message",
  empty: "No matches",
  zoom: "Text size",
  closeFind: "Close find",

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
  newTerminal: "新建终端",
  rename: "重命名",
  remove: "关闭标签",
  split: "分屏",
  single: "取消分屏",
  find: "查找",
  previous: "上一个",
  next: "下一个",
  attach: "添加到消息",
  selection: "选区",
  screen: "当前画面",
  command: "上一条命令",
  status: "退出码",
  raw: "共享实时输出",
  detach: "暂时断开",
  reconnect: "重新连接",
  detached: "一分钟内可重新连接到原进程。",
  cancel: "取消",
  added: "已添加到消息",
  empty: "无匹配项",
  zoom: "字号",
  closeFind: "关闭查找",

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
  newTerminal: "新增終端機",
  rename: "重新命名",
  remove: "關閉分頁",
  split: "分割",
  single: "單一窗格",
  find: "尋找",
  previous: "上一個",
  next: "下一個",
  attach: "加入訊息",
  selection: "選取範圍",
  screen: "目前畫面",
  command: "上一個指令",
  status: "結束碼",
  raw: "分享即時輸出",
  detach: "暫時中斷",
  reconnect: "重新連線",
  detached: "一分鐘內可重新連線至原程序。",
  cancel: "取消",
  added: "已加入訊息",
  empty: "無相符項目",
  zoom: "字級",
  closeFind: "關閉尋找",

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
  return (
    <TerminalTabs
      key={JSON.stringify([context.sessionId, path])}
      {...props}
      path={path}
    />
  );
}

type Tab = { id: number; name?: string };

function TerminalTabs(props: PluginComponentProps & { path: string }) {
  const t = useTranslator(catalogs, props.locale);
  const next = useRef(2);
  const [tabs, setTabs] = useState<Tab[]>([{ id: 1 }]);
  const [selected, select] = useState(1);
  const [split, setSplit] = useState<number>();
  const [renaming, setRenaming] = useState(false);
  const current = tabs.find((tab) => tab.id === selected)!;
  const title = (tab: Tab) => tab.name ?? t("terminal") + " " + tab.id;
  function add(side: boolean) {
    const id = next.current++;
    setTabs([...tabs, { id }]);
    setSplit(side ? selected : undefined);
    select(id);
    setRenaming(false);
  }
  return (
    <section style={styles.pane} aria-label={t("terminal")}>
      <style>{terminalCSS}</style>
      <div style={styles.toolbar}>
        {tabs.map((tab) => (
          <ToggleButton
            key={tab.id}
            size="sm"
            variant="ghost"
            pressed={selected === tab.id}
            onPressedChange={() => {
              if (split === tab.id) setSplit(selected);
              select(tab.id);
              setRenaming(false);
            }}
          >
            {title(tab)}
          </ToggleButton>
        ))}
        <Button
          size="sm"
          variant="ghost"
          aria-label={t("newTerminal")}
          onClick={() => add(false)}
        >
          ＋
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => {
            if (split) setSplit(undefined);
            else if (tabs.length === 1) add(true);
            else setSplit(tabs.find((tab) => tab.id !== selected)?.id);
          }}
        >
          {split ? t("single") : t("split")}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => setRenaming(!renaming)}
        >
          {t("rename")}
        </Button>
        {tabs.length > 1 && (
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              const kept = tabs.filter((tab) => tab.id !== selected);
              select(split ?? kept[0]!.id);
              setSplit(undefined);
              setTabs(kept);
              setRenaming(false);
            }}
          >
            {t("remove")}
          </Button>
        )}
      </div>
      {renaming && (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            const name = String(
              new FormData(event.currentTarget).get("name"),
            ).trim();
            setTabs(
              tabs.map((tab) =>
                tab.id === selected
                  ? { id: tab.id, name: name || undefined }
                  : tab,
              ),
            );
            setRenaming(false);
          }}
        >
          <Input
            name="name"
            autoFocus
            defaultValue={title(current)}
            maxLength={60}
            aria-label={t("rename")}
            onKeyDown={(event) => {
              if (event.key === "Escape") setRenaming(false);
            }}
          />
        </form>
      )}
      <div
        style={{
          flex: 1,
          display: "grid",
          minHeight: 0,
          gap: space.s2,
          gridTemplateColumns: split
            ? "repeat(auto-fit,minmax(min(310px,100%),1fr))"
            : "minmax(0,1fr)",
          gridAutoRows: "minmax(0,1fr)",
        }}
      >
        {tabs.map((tab) => {
          const shown = selected === tab.id || split === tab.id;
          return (
            <div
              key={tab.id}
              style={{
                display: shown ? "block" : "none",
                minWidth: 0,
                minHeight: 0,
              }}
            >
              <TerminalPane
                {...props}
                shown={shown}
                title={title(tab)}
                start={tab.id > 1}
              />
            </div>
          );
        })}
      </div>
    </section>
  );
}

function TerminalPane({
  context,
  locale,
  path,
  title,
  shown,
  start,
}: PluginComponentProps & {
  path: string;
  title: string;
  shown: boolean;
  start: boolean;
}) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible() && shown;
  const [cwd, setCwd] = useState(path);
  const [last, setLast] = useState<CommandResult>();
  const [searching, setSearching] = useState(false);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState(true);
  const [selected, setSelected] = useState(false);
  const [snapshot, setSnapshot] = useState<{ label: string; text: string }>();
  const [feedback, setFeedback] = useState("");
  const [fontSize, setFontSize] = useState(13);
  const search = useRef<SearchAddon | null>(null);
  const queued = useRef(0);
  const written = useRef(0);
  const initial = useRef(start);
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
      if (message.type === "output" && terminal.current) {
        const seq = message.seq;
        if (seq <= queued.current) {
          if (seq <= written.current) send({ type: "ack", seq });
          return;
        }
        queued.current = seq;
        terminal.current.write(
          Uint8Array.from(atob(message.data), (byte) => byte.charCodeAt(0)),
          () => {
            written.current = seq;
            send({ type: "ack", seq });
          },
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
      scrollback: 10000,
      fontSize,
      lineHeight: 1.15,
      macOptionIsMeta: true,
      screenReaderMode: true,
      theme: {
        background: color.backgroundColor,
        foreground: color.color,
        cursor: color.color,
      },
    });
    const addon = new FitAddon();
    screen.loadAddon(addon);
    const finder = new SearchAddon();
    search.current = finder;
    screen.loadAddon(finder);
    screen.open(element);
    const disconnect = integrate(
      screen,
      context,
      path,
      element,
      setCwd,
      setLast,
    );
    const changed = screen.onSelectionChange(() =>
      setSelected(screen.hasSelection()),
    );
    screen.attachCustomKeyEventHandler((event) => {
      if (
        (event.metaKey || (event.ctrlKey && event.shiftKey)) &&
        event.key.toLowerCase() === "f"
      ) {
        if (event.type === "keydown") setSearching(true);
        event.preventDefault();
        return false;
      }
      return true;
    });
    const appearance = new MutationObserver(() => {
      const style = getComputedStyle(element);
      screen.options.theme = {
        background: style.backgroundColor,
        foreground: style.color,
        cursor: style.color,
      };
    });
    appearance.observe(element.ownerDocument.documentElement, {
      attributes: true,
      attributeFilter: ["class", "style", "data-theme"],
    });
    const input = screen.onData((data) => {
      // Keep escaped UTF-8 input below the local socket packet limit.
      for (let i = 0; i < data.length;) {
        let end = Math.min(i + 8192, data.length);
        if (end < data.length && /[\uD800-\uDBFF]/u.test(data[end - 1]!)) end--;
        if (!send({ type: "input", data: data.slice(i, end) })) break;
        i = end;
      }
    });
    terminal.current = screen;
    fit.current = addon;
    return () => {
      appearance.disconnect();
      changed.dispose();
      disconnect();
      search.current = null;
      input.dispose();
      screen.dispose();
      terminal.current = null;
      fit.current = null;
    };
  }, [send, context, path]);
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
      if (screen.options.fontSize !== fontSize)
        screen.options.fontSize = fontSize;
      addon.fit();
      if (initial.current) {
        initial.current = false;
        open({ width: screen.cols, height: screen.rows });
      }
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
  }, [visible, ready, send, fontSize]);

  function find(value: string, previous = false) {
    setQuery(value);
    setFound(
      !value ||
        !!(previous
          ? search.current?.findPrevious(value)
          : search.current?.findNext(value)),
    );
  }
  const begin = (resume: boolean) => {
    const screen = terminal.current;
    if (!screen) return;
    fit.current?.fit();
    if (!resume) {
      screen.reset();
      setSnapshot(undefined);
      setLast(undefined);
      setCwd(path);
      setFeedback("");
      queued.current = 0;
      written.current = 0;
    }
    lastSize.current = screen.cols + "x" + screen.rows;
    open({ width: screen.cols, height: screen.rows }, resume);
  };
  const capture = (label: string, text: string, at = cwd) => {
    if (!text) return;
    setFeedback("");
    setSnapshot({ label: title + " · " + label, text: at + "\n" + text });
  };
  return (
    <section aria-label={title} style={{ ...styles.pane, padding: 0 }}>
      <div style={styles.toolbar}>
        <span title={cwd} style={styles.directory}>
          <Icon glyph={Folder} size="sm" style={{ flexShrink: 0 }} />
          <bdi style={styles.directoryName}>
            {workspaceLabels([cwd]).get(cwd) ?? cwd}
          </bdi>
        </span>
        {last && (
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              capture(
                t("command") + " · " + t("status") + " " + last.status,
                last.text,
                last.directory,
              )
            }
          >
            {t("status")} {last.status}
          </Button>
        )}
        <Button
          size="sm"
          variant="ghost"
          onClick={() => setSearching(!searching)}
        >
          {t("find")}
        </Button>
        {ready ? (
          <>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => send({ type: "detach" })}
            >
              {t("detach")}
            </Button>
            <Button size="sm" variant="ghost" onClick={close}>
              {t("close")}
            </Button>
          </>
        ) : (
          <>
            {state?.phase === "detached" && (
              <Button size="sm" variant="primary" onClick={() => begin(true)}>
                {t("reconnect")}
              </Button>
            )}
            {state?.phase !== "detached" && (
              <Button
                size="sm"
                variant="tertiary"
                disabled={state?.phase === "connecting"}
                onClick={() => begin(false)}
              >
                {state?.phase === "connecting"
                  ? t("opening")
                  : t("openTerminal")}
              </Button>
            )}
          </>
        )}
      </div>
      {searching && (
        <div style={styles.toolbar}>
          <Input
            autoFocus
            aria-label={t("find")}
            value={query}
            onChange={(event) => find(event.target.value)}
            onKeyDown={(event) => {
              if (event.nativeEvent.isComposing) return;
              if (event.key === "Enter") find(query, event.shiftKey);
              if (event.key === "Escape") {
                setSearching(false);
                terminal.current?.focus();
              }
            }}
          />
          <Button size="sm" variant="ghost" onClick={() => find(query, true)}>
            {t("previous")}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => find(query)}>
            {t("next")}
          </Button>
          {!found && <span role="status">{t("empty")}</span>}
          <Button
            size="sm"
            variant="ghost"
            aria-label={t("closeFind")}
            onClick={() => setSearching(false)}
          >
            ×
          </Button>
        </div>
      )}
      {state?.error && (
        <p role="alert" style={styles.error}>
          {state.error}
        </p>
      )}
      {state?.phase === "detached" && (
        <span role="status">{t("detached")}</span>
      )}
      <div ref={holder} style={styles.terminal} />
      {(ready || queued.current > 0) && (
        <div style={styles.toolbar}>
          <Button
            size="sm"
            variant="ghost"
            aria-label={t("zoom") + " −"}
            disabled={fontSize <= 9}
            onClick={() => setFontSize((n) => n - 1)}
          >
            −
          </Button>
          <Button
            size="sm"
            variant="ghost"
            aria-label={t("zoom") + " +"}
            disabled={fontSize >= 28}
            onClick={() => setFontSize((n) => n + 1)}
          >
            ＋
          </Button>
          {context.composer && (
            <>
              <Button
                size="sm"
                variant="ghost"
                disabled={!selected}
                onClick={() =>
                  capture(
                    t("selection"),
                    terminal.current?.getSelection() ?? "",
                  )
                }
              >
                {t("selection")}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  if (terminal.current)
                    capture(t("screen"), screenText(terminal.current));
                }}
              >
                {t("screen")}
              </Button>
              {ready && (
                <ShareButton
                  label={t("raw")}
                  reference={state.reference}
                  toggle={() =>
                    send({ type: "share", enabled: !state.reference })
                  }
                  t={t}
                  supported
                />
              )}
            </>
          )}
          {feedback && <span role="status">{feedback}</span>}
        </div>
      )}
      {snapshot && (
        <Snapshot
          value={snapshot}
          dismiss={() => setSnapshot(undefined)}
          added={setFeedback}
          context={context}
          locale={locale}
        />
      )}
    </section>
  );
}

function Snapshot({
  value,
  dismiss,
  added,
  context,
  locale,
}: PluginComponentProps & {
  value: { label: string; text: string };
  dismiss: () => void;
  added: (value: string) => void;
}) {
  const t = useTranslator(catalogs, locale);
  return (
    <div style={{ maxHeight: "45%", overflow: "auto" }}>
      <bdi>{value.label}</bdi>
      <pre
        style={{
          whiteSpace: "pre-wrap",
          overflowWrap: "anywhere",
          userSelect: "text",
        }}
      >
        {value.text}
      </pre>
      <div style={styles.toolbar}>
        {context.composer && (
          <Button
            size="sm"
            variant="primary"
            onClick={() => {
              if (context.composer?.addReference(value)) {
                added(t("added"));
                dismiss();
              } else added(t("composerUnavailable"));
            }}
          >
            {t("attach")}
          </Button>
        )}
        <Button size="sm" variant="ghost" onClick={dismiss}>
          {t("cancel")}
        </Button>
      </div>
    </div>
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
    },
    labels,
  );
  const ready = state?.phase === "ready";
  const url = draft ?? (frame?.url === "about:blank" ? "" : (frame?.url ?? ""));

  useEffect(() => {
    const element = viewport.current;
    if (!ready || !element || !visible) return;
    const resize = new ResizeObserver(() => {
      const size = viewportSize(element);
      if (size) send({ type: "resize", ...size });
    });
    resize.observe(element);
    send({ type: "watch", enabled: true });
    return () => {
      resize.disconnect();
      send({ type: "watch", enabled: false });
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
  label,
  reference,
  toggle,
  t,
  supported,
}: {
  label?: string;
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
      aria-label={reference ? t("unshare") : (label ?? t("share"))}
    >
      {reference ? t("shared") : (label ?? t("share"))}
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
