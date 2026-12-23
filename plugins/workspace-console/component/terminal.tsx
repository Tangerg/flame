import {
  type PluginComponentProps,
  useTranslator,
  failureText,
} from "@flame/component-sdk";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import {
  catalogs,
  styles,
  ConsoleToggle,
  ShareButton,
  Snapshot,
  sendText,
  useLaunchFocus,
} from "./surface";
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
import {
  Bell,
  ChevronDown,
  ChevronUp,
  Columns,
  FileTerminal,
  Folder,
  FontDecrease,
  FontIncrease,
  Link,
  Pencil,
  Plus,
  RectangleHorizontal,
  Rows,
  Search,
  TextSelect,
  X,
} from "@flame/icons/react";
import {
  Button,
  type ButtonProps,
  Icon,
  Input,
  SearchField,
  handoffFocus,
  isImeKey,
  ToggleButton,
  Tooltip,
  useContentVisible,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useConsoleChannel } from "./channel";

const terminalStyles = `${terminalCSS}
.xterm { text-spacing-trim: space-all; text-autospace: no-autospace; }
[data-terminal-split-icon="columns"] { display: none; }
/* Two 310px terminals and the gap between them. */
@container flame-terminal (min-width: 628px) {
  [data-terminal-split] { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  [data-terminal-split-icon="columns"] { display: block; }
  [data-terminal-split-icon="rows"] { display: none; }
}
`;

export function TerminalView(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  if (!context.sessionId || !context.workspace) return <p>{t("choose")}</p>;
  const path = context.workspace.hostPath;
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
  const renameButton = useRef<HTMLButtonElement>(null);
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
    <section
      style={{ ...styles.pane, container: "flame-terminal / inline-size" }}
      aria-label={t("terminal")}
    >
      <style>{terminalStyles}</style>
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
        <Tooltip.Button
          size="sm"
          variant="ghost"
          isIconOnly
          aria-label={t("newTerminal")}
          onClick={() => add(false)}
        >
          <Icon glyph={Plus} />
        </Tooltip.Button>
        <Tooltip.Button
          size="sm"
          variant="ghost"
          isIconOnly
          aria-label={split ? t("single") : t("split")}
          onClick={() => {
            if (split) setSplit(undefined);
            else if (tabs.length === 1) add(true);
            else setSplit(tabs.find((tab) => tab.id !== selected)?.id);
          }}
        >
          {split ? (
            <Icon glyph={RectangleHorizontal} />
          ) : (
            <>
              <Icon glyph={Rows} data-terminal-split-icon="rows" />
              <Icon glyph={Columns} data-terminal-split-icon="columns" />
            </>
          )}
        </Tooltip.Button>
        <Tooltip.Button
          size="sm"
          variant="ghost"
          isIconOnly
          ref={renameButton}
          aria-expanded={renaming}
          aria-label={t("rename")}
          onClick={() => setRenaming(!renaming)}
        >
          <Icon glyph={Pencil} />
        </Tooltip.Button>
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
            handoffFocus(event.currentTarget, renameButton.current);
            setRenaming(false);
          }}
        >
          <Input
            name="name"
            autoFocus
            defaultValue={title(current)}
            onFocus={(event) => event.currentTarget.select()}
            maxLength={60}
            aria-label={t("rename")}
            onKeyDown={(event) => {
              if (event.key !== "Escape" || isImeKey(event.nativeEvent)) return;
              event.preventDefault();
              event.stopPropagation();
              handoffFocus(event.currentTarget, renameButton.current);
              setRenaming(false);
            }}
          />
        </form>
      )}
      <div
        data-terminal-split={split ? "" : undefined}
        style={{
          flex: 1,
          display: "grid",
          minHeight: 0,
          gap: space.s2,
          gridAutoColumns: "minmax(0,1fr)",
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
  const snapshotTrigger = useRef<HTMLElement>(null);
  const [snapshot, setSnapshot] = useState<{ label: string; text: string }>();
  const [feedback, setFeedback] = useState("");
  const [fontSize, setFontSize] = useState(13);
  const search = useRef<SearchAddon | null>(null);
  const findInput = useRef<HTMLInputElement>(null);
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
      if (message.type === "output" && terminal.current) {
        const seq = message.seq;
        if (seq <= queued.current) {
          if (seq <= written.current) send({ type: "ack", seq });
          return;
        }
        if (seq !== queued.current + 1)
          throw new Error("terminal output sequence was interrupted");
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
  const connectionButton = useRef<HTMLButtonElement>(null);
  useLaunchFocus(
    ready,
    () => findInput.current ?? terminal.current?.textarea,
    connectionButton,
  );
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
    const changed = screen.onSelectionChange(() => {
      // A search that reselects the same range may only emit the initial clear.
      queueMicrotask(() => {
        if (terminal.current === screen) setSelected(screen.hasSelection());
      });
    });
    screen.attachCustomKeyEventHandler((event) => {
      if (
        (event.metaKey || (event.ctrlKey && event.shiftKey)) &&
        event.key.toLowerCase() === "f"
      ) {
        if (event.type === "keydown") {
          setSearching(true);
          findInput.current?.focus();
          findInput.current?.select();
        }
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
    const match = previous
      ? search.current?.findPrevious(value)
      : search.current?.findNext(value);
    setFound(!value || !!match);
  }
  function closeFind() {
    setSearching(false);
    terminal.current?.focus();
  }
  const reconnect = () => {
    const screen = terminal.current;
    if (!screen) return;
    fit.current?.fit();
    lastSize.current = screen.cols + "x" + screen.rows;
    open({ width: screen.cols, height: screen.rows }, true);
  };
  const connecting = state?.phase === "connecting";
  const connection: ButtonProps = ready
    ? {
        variant: "ghost",
        children: t("detach"),
        onClick: () => send({ type: "detach" }),
      }
    : state?.phase === "detached"
      ? { variant: "primary", children: t("reconnect"), onClick: reconnect }
      : {
          variant: "tertiary",
          children: connecting ? t("opening") : t("openTerminal"),
          onClick: startNew,
        };
  const capture = (
    trigger: HTMLElement,
    label: string,
    text: string,
    at = cwd,
  ) => {
    if (!text) return;
    snapshotTrigger.current = trigger;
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
            onClick={(event) =>
              capture(
                event.currentTarget,
                t("command") + " · " + t("status") + " " + last.status,
                last.clipped ? t("clipped") + "\n" + last.text : last.text,
                last.directory,
              )
            }
          >
            {t("status")} {last.status}
          </Button>
        )}
        <Tooltip.Button
          size="sm"
          variant="ghost"
          isIconOnly
          aria-label={t("find")}
          aria-expanded={searching}
          onClick={() => (searching ? closeFind() : setSearching(true))}
        >
          <Icon glyph={Search} />
        </Tooltip.Button>
        <Button
          ref={connectionButton}
          size="sm"
          {...connection}
          autoFocus={visible && start && !state}
          isPending={connecting}
        />
        {ready && (
          <Button
            size="sm"
            variant="ghost"
            onClick={(event) => {
              handoffFocus(event.currentTarget, connectionButton.current);
              close();
            }}
          >
            {t("close")}
          </Button>
        )}
      </div>
      {searching && (
        <div
          style={{ ...styles.toolbar, flexWrap: "nowrap", gap: space.s1 }}
          onKeyDownCapture={(event) => {
            if (event.key !== "Escape" || isImeKey(event.nativeEvent)) return;
            event.preventDefault();
            event.stopPropagation();
            closeFind();
          }}
        >
          <SearchField
            variant="secondary"
            style={{ flex: 1, minWidth: 0 }}
            value={query}
            onValueChange={(value) => find(value)}
          >
            <SearchField.Group>
              <SearchField.SearchIcon />
              <SearchField.Input
                ref={findInput}
                autoFocus
                aria-label={t("find")}
                placeholder={t("find")}
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                onFocus={(event) => event.currentTarget.select()}
                onKeyDown={(event) => {
                  if (event.key !== "Enter" || isImeKey(event.nativeEvent))
                    return;
                  event.preventDefault();
                  find(query, event.shiftKey);
                }}
              />
              <span role="status" style={styles.findStatus}>
                {found ? "" : t("empty")}
              </span>
            </SearchField.Group>
          </SearchField>
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={t("previous")}
            shortcut="⇧⏎"
            disabled={!query}
            onClick={() => find(query, true)}
          >
            <Icon glyph={ChevronUp} />
          </Tooltip.Button>
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={t("next")}
            shortcut="⏎"
            disabled={!query}
            onClick={() => find(query)}
          >
            <Icon glyph={ChevronDown} />
          </Tooltip.Button>
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={t("closeFind")}
            shortcut="Esc"
            onClick={closeFind}
          >
            <Icon glyph={X} />
          </Tooltip.Button>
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
        <div style={{ ...styles.toolbar, gap: space.s1 }}>
          {ready && integrated && (
            <ConsoleToggle
              glyph={Bell}
              label={armed ? t("waiting") : t("notify")}
              pressed={armed}
              disabled={asking}
              onPressedChange={() => void toggleReminder()}
            />
          )}
          {context.views && (
            <ConsoleToggle
              glyph={Link}
              label={t("links")}
              pressed={!!origins}
              onPressedChange={(show) =>
                setOrigins(
                  show && terminal.current
                    ? localAddresses(terminal.current)
                    : undefined,
                )
              }
            />
          )}
          {failure && (
            <Button
              size="sm"
              variant="ghost"
              onClick={(event) => {
                const screen = terminal.current;
                if (!screen) return;
                if (
                  failure.marker.isDisposed ||
                  screen.buffer.active.type !== "normal"
                )
                  capture(
                    event.currentTarget,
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
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={t("decreaseText")}
            disabled={fontSize <= 9}
            onClick={() => setFontSize((n) => n - 1)}
          >
            <Icon glyph={FontDecrease} />
          </Tooltip.Button>
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={t("increaseText")}
            disabled={fontSize >= 28}
            onClick={() => setFontSize((n) => n + 1)}
          >
            <Icon glyph={FontIncrease} />
          </Tooltip.Button>
          {context.composer && (
            <>
              <Tooltip.Button
                size="sm"
                variant="ghost"
                isIconOnly
                aria-label={t("previewSelection")}
                style={{ marginInlineStart: "auto" }}
                disabled={!selected}
                onClick={(event) =>
                  capture(
                    event.currentTarget,
                    t("selection"),
                    terminal.current?.getSelection() ?? "",
                  )
                }
              >
                <Icon glyph={TextSelect} />
              </Tooltip.Button>
              <Tooltip.Button
                isIconOnly
                aria-label={t("previewOutput")}
                size="sm"
                variant="ghost"
                onClick={(event) => {
                  if (terminal.current)
                    capture(
                      event.currentTarget,
                      t("screen"),
                      screenText(terminal.current),
                    );
                }}
              >
                <Icon glyph={FileTerminal} />
              </Tooltip.Button>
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
          trigger={snapshotTrigger}
          returnFocus={() => findInput.current ?? terminal.current?.textarea}
          dismiss={() => setSnapshot(undefined)}
          onFeedback={setFeedback}
          context={context}
          locale={locale}
        />
      )}
    </section>
  );
}
