import {
  type PluginComponentProps,
  useTranslator,
  failureText,
} from "@flame/component-sdk";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import { catalogs, styles, ShareButton, Snapshot, sendText } from "./surface";
import { Terminal } from "@xterm/xterm";
import { SearchAddon } from "@xterm/addon-search";
import {
  integrate,
  localAddresses,
  screenText,
  type CommandResult,
} from "./terminal-screen";
import { FitAddon } from "@xterm/addon-fit";
import terminalCSS from "@xterm/xterm/css/xterm.css?raw";
import { Folder } from "@flame/icons/react";
import {
  Button,
  Icon,
  Input,
  ToggleButton,
  useContentVisible,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useConsoleChannel } from "./channel";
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

type Tab = { id: number; name?: string; process: number; last?: CommandResult };

function TerminalTabs(props: PluginComponentProps & { path: string }) {
  const t = useTranslator(catalogs, props.locale);
  const next = useRef(2);
  const [tabs, setTabs] = useState<Tab[]>([{ id: 1, process: 0 }]);
  const [selected, select] = useState(1);
  const [split, setSplit] = useState<number>();
  const [renaming, setRenaming] = useState(false);
  const current = tabs.find((tab) => tab.id === selected)!;
  const title = (tab: Tab) => tab.name ?? t("terminal") + " " + tab.id;
  function add(side: boolean) {
    const id = next.current++;
    setTabs([...tabs, { id, process: 1 }]);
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
            {tab.last?.status ? (
              <span aria-label={t("status") + " " + tab.last.status}>
                {" "}
                · {tab.last.status}
              </span>
            ) : null}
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
            aria-label={t("stopTab")}
            title={t("stopTab")}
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
                tab.id === selected ? { ...tab, name: name || undefined } : tab,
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
              {/* A fresh PTY needs a new parser and write queue. Reattachment
                  keeps this instance, including any writes still being parsed. */}
              <TerminalPane
                key={tab.process}
                {...props}
                shown={shown}
                title={title(tab)}
                last={tab.last}
                setLast={(last) =>
                  setTabs((current) =>
                    current.map((value) =>
                      value.id === tab.id ? { ...value, last } : value,
                    ),
                  )
                }
                start={tab.process > 0}
                startNew={() =>
                  setTabs((current) =>
                    current.map((value) =>
                      value.id === tab.id
                        ? {
                            ...value,
                            process: value.process + 1,
                            last: undefined,
                          }
                        : value,
                    ),
                  )
                }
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
  last,
  setLast,
  start,
  startNew,
}: PluginComponentProps & {
  path: string;
  title: string;
  shown: boolean;
  last?: CommandResult;
  setLast: (value: CommandResult) => void;
  start: boolean;
  startNew(): void;
}) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible() && shown;
  const [cwd, setCwd] = useState(path);
  const [failure, setFailure] = useState<CommandResult>();
  const [origins, setOrigins] = useState<string[]>();
  const [integrated, setIntegrated] = useState(false);
  const [armed, setArmed] = useState(false);
  const [asking, setAsking] = useState(false);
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
  const reminder = useRef<AbortController | null>(null);
  function cancelReminder() {
    reminder.current?.abort();
    reminder.current = null;
    setArmed(false);
    setAsking(false);
  }
  useEffect(() => {
    if (!ready) cancelReminder();
    return () => reminder.current?.abort();
  }, [ready, context.signal]);

  async function toggleReminder() {
    if (reminder.current) {
      cancelReminder();
      return;
    }
    const attempt = new AbortController();
    reminder.current = attempt;
    setAsking(true);
    setFeedback("");
    try {
      const permission = await context.notifications.requestAuthorization();
      if (attempt.signal.aborted) return;
      if (permission === "granted") setArmed(true);
      else {
        cancelReminder();
        setFeedback(t("noNotify"));
      }
    } catch (error) {
      if (!attempt.signal.aborted) {
        cancelReminder();
        setFeedback(failureText(error, t("noNotify")));
      }
    } finally {
      if (!attempt.signal.aborted) setAsking(false);
    }
  }
  const completed = useEffectEvent((result: CommandResult) => {
    setLast(result);
    if (result.status) setFailure(result);
    if (!reminder.current) return;
    cancelReminder();
    if (!armed || !context.sessionId) return;
    const channel = context.notifications;
    void channel
      .send({
        id: crypto.randomUUID(),
        sessionId: context.sessionId,
        title: channel.applicationName + " · " + t("terminal"),
        body: t("finished") + " · " + t("status") + " " + result.status,
      })
      .then((sent) => {
        if (!sent && !context.signal.aborted) setFeedback(t("noNotify"));
      })
      .catch((error) => {
        if (!context.signal.aborted)
          setFeedback(failureText(error, t("noNotify")));
      });
  });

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
      completed,
      () => setIntegrated(true),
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
    const input = screen.onData((data) =>
      sendText(data, (chunk) => send({ type: "input", data: chunk })),
    );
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
  const reconnect = () => {
    const screen = terminal.current;
    if (!screen) return;
    fit.current?.fit();
    lastSize.current = screen.cols + "x" + screen.rows;
    open({ width: screen.cols, height: screen.rows }, true);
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
                last.clipped ? t("clipped") + "\n" + last.text : last.text,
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
              <Button size="sm" variant="primary" onClick={reconnect}>
                {t("reconnect")}
              </Button>
            )}
            {state?.phase !== "detached" && (
              <Button
                size="sm"
                variant="tertiary"
                disabled={state?.phase === "connecting"}
                onClick={startNew}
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
      {origins && (
        <div style={{ ...styles.toolbar, maxHeight: "25%", overflow: "auto" }}>
          {!origins.length && <span role="status">{t("noLinks")}</span>}
          {origins.map((origin) => (
            <Button
              key={origin}
              variant="ghost"
              size="sm"
              onClick={(event) =>
                context.views?.open("browser", origin, event.currentTarget)
              }
            >
              {origin}
            </Button>
          ))}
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
          {ready && integrated && (
            <ToggleButton
              size="sm"
              variant="ghost"
              pressed={armed}
              disabled={asking}
              onPressedChange={() => void toggleReminder()}
            >
              {armed ? t("waiting") : t("notify")}
            </ToggleButton>
          )}
          {context.views && (
            <ToggleButton
              size="sm"
              variant="ghost"
              pressed={!!origins}
              onPressedChange={(show) =>
                setOrigins(
                  show && terminal.current
                    ? localAddresses(terminal.current)
                    : undefined,
                )
              }
            >
              {t("links")}
            </ToggleButton>
          )}
          {failure && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                const screen = terminal.current;
                if (!screen) return;
                if (
                  failure.marker.isDisposed ||
                  screen.buffer.active.type !== "normal"
                )
                  capture(
                    t("status") + " " + failure.status,
                    failure.text,
                    failure.directory,
                  );
                else {
                  screen.scrollToLine(failure.marker.line);
                  screen.focus();
                }
              }}
            >
              {t("jump")}
            </Button>
          )}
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
