import {
  type PluginComponentProps,
  useTranslator,
  failureText,
} from "@flame/component-sdk";
import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { Snapshot, type TerminalCapture } from "./snapshot";
import {
  styles,
  ConsoleToggle,
  ShareButton,
  sendText,
  useLaunchFocus,
} from "./surface";
import { catalogs } from "./catalogs";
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
  FileTerminal,
  Folder,
  FontDecrease,
  FontIncrease,
  Link,
  Pencil,
  Search,
  SquareStop,
  TerminalSquare,
  Unplug,
  TextSelect,
  X,
} from "@flame/icons/react";
import {
  Button,
  ConfirmDialog,
  ContextBar,
  DialogPresence,
  EmptyState,
  FindBar,
  FormDialog,
  FormField,
  Icon,
  Input,
  MoreMenu,
  Notice,
  SplitView,
  type SplitSelection,
  Tooltip,
  useContentVisible,
  useFindBar,
} from "@flame/ui";
import { color, space } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useConsoleChannel } from "./channel";

const terminalStyles = `${terminalCSS}
.xterm { text-spacing-trim: space-all; text-autospace: no-autospace; }
`;

export function TerminalView(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  if (!context.sessionId || !context.workspace)
    return <EmptyState icon={TerminalSquare} title={t("choose")} />;
  const path = context.workspace.hostPath;
  return (
    <TerminalTabs
      key={JSON.stringify([context.sessionId, path])}
      {...props}
      path={path}
    />
  );
}

type Tab = {
  value: string;
  name?: string;
  process: number;
  last?: CommandResult;
};

function TerminalTabs(props: PluginComponentProps & { path: string }) {
  const t = useTranslator(catalogs, props.locale);
  const next = useRef(2);
  const [tabs, setTabs] = useState<Tab[]>([{ value: "1", process: 0 }]);
  const [selection, select] = useState<SplitSelection>({ active: "1" });
  const { active: selected, beside: split } = selection;
  const menu = useRef<HTMLButtonElement>(null);
  const [dialog, setDialog] = useState<"rename" | "close">();
  const [name, setName] = useState("");
  const index = tabs.findIndex((tab) => tab.value === selected);
  const current = tabs[index]!;
  const neighbor = tabs[index + 1] ?? tabs[index - 1];
  const title = (tab: Tab) => tab.name ?? t("terminal") + " " + tab.value;
  function add() {
    const value = String(next.current++);
    setTabs((items) => [...items, { value, process: 1 }]);
    return value;
  }
  return (
    <section style={styles.pane} aria-label={t("terminal")}>
      <style>{terminalStyles}</style>
      <SplitView
        label={t("terminal")}
        allLabel={t("allTerminals")}
        splitLabel={t("split")}
        singleLabel={t("single")}
        selection={selection}
        onSelectionChange={select}
        add={{ label: t("newTerminal"), create: add }}
        items={tabs.map((tab) => ({
          ...tab,
          label: title(tab),
          detail: tab.last?.status ? (
            <span
              aria-label={t("status") + " " + tab.last.status}
              style={{ color: color.dangerSoftForeground }}
            >
              {tab.last.status}
            </span>
          ) : undefined,
        }))}
        actions={
          <MoreMenu ref={menu} label={t("tabActions") + " · " + title(current)}>
            <MoreMenu.Item
              label={t("rename")}
              icon={Pencil}
              onAfterClose={() => {
                setName(title(current));
                setDialog("rename");
              }}
            />
            {tabs.length > 1 && (
              <MoreMenu.Item
                label={t("remove")}
                icon={X}
                variant="danger"
                onAfterClose={() => setDialog("close")}
              />
            )}
          </MoreMenu>
        }
      >
        {(tab) => {
          const startNew = () =>
            setTabs((items) =>
              items.map((item) =>
                item.value === tab.value
                  ? { ...item, process: item.process + 1, last: undefined }
                  : item,
              ),
            );
          return tab.process === 0 ? (
            <div style={styles.start}>
              <EmptyState
                icon={TerminalSquare}
                title={
                  split
                    ? tab.label
                    : (workspaceLabels([props.path]).get(props.path) ??
                      props.path)
                }
                style={{ marginBlock: "auto" }}
                action={
                  <Button variant="primary" onClick={startNew}>
                    {t("openTerminal")}
                  </Button>
                }
              />
            </div>
          ) : (
            <TerminalPane
              key={tab.process}
              {...props}
              split={!!split}
              title={tab.label}
              last={tab.last}
              setLast={(last) =>
                setTabs((items) =>
                  items.map((item) =>
                    item.value === tab.value ? { ...item, last } : item,
                  ),
                )
              }
              startNew={startNew}
            />
          );
        }}
      </SplitView>
      <DialogPresence>
        {dialog === "rename" && (
          <FormDialog
            open
            title={t("rename")}
            size="sm"
            submitLabel={t("common.save")}
            cancelLabel={t("common.cancel")}
            finalFocus={menu}
            onClose={() => setDialog(undefined)}
            onSubmit={() => {
              setTabs((items) =>
                items.map((tab) =>
                  tab.value === selected
                    ? { ...tab, name: name.trim() || undefined }
                    : tab,
                ),
              );
              setDialog(undefined);
            }}
          >
            <FormField label={t("name")}>
              <Input
                fullWidth
                value={name}
                onChange={(event) => setName(event.target.value)}
                maxLength={60}
              />
            </FormField>
          </FormDialog>
        )}
        {dialog === "close" && (
          <ConfirmDialog
            open
            destructive
            title={t("remove") + " · " + title(current)}
            description={t("stopTab")}
            confirmLabel={t("remove")}
            cancelLabel={t("common.cancel")}
            finalFocus={menu}
            onCancel={() => setDialog(undefined)}
            onConfirm={() => {
              const kept = tabs.filter((tab) => tab.value !== selected);
              select({ active: split ?? neighbor!.value });
              setTabs(kept);
              setDialog(undefined);
            }}
          />
        )}
      </DialogPresence>
    </section>
  );
}

function TerminalPane({
  context,
  locale,
  path,
  title,
  last,
  setLast,
  split,
  startNew,
}: PluginComponentProps & {
  path: string;
  title: string;
  last?: CommandResult;
  setLast: (value: CommandResult) => void;
  split: boolean;
  startNew(): void;
}) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const [cwd, setCwd] = useState(path);
  const [failure, setFailure] = useState<CommandResult>();
  const [origins, setOrigins] = useState<string[]>();
  const [integrated, setIntegrated] = useState(false);
  const [armed, setArmed] = useState(false);
  const [asking, setAsking] = useState(false);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState(true);
  const [selected, setSelected] = useState(false);
  const snapshotTrigger = useRef<HTMLElement>(null);
  const [snapshot, setSnapshot] = useState<TerminalCapture>();
  const [stopping, setStopping] = useState(false);
  const [feedback, setFeedback] = useState("");
  const [fontSize, setFontSize] = useState(13);
  const search = useRef<SearchAddon | null>(null);
  const queued = useRef(0);
  const written = useRef(0);
  const initial = useRef(true);
  const holder = useRef<HTMLDivElement>(null);
  const terminal = useRef<Terminal | null>(null);
  const finder = useFindBar({ returnFocus: () => terminal.current?.focus() });
  const {
    show: showFind,
    bar: { inputRef: findInput },
  } = finder;
  const fit = useRef<FitAddon | null>(null);
  const lastSize = useRef<string>("");
  const { state, send, open, close, dismissError } = useConsoleChannel(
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
    t,
  );
  const ready = state?.phase === "ready";
  const actions = useRef<HTMLButtonElement>(null);
  const connectionButton = useRef<HTMLButtonElement>(null);
  const inputLabel = t("input") + " · " + title;
  useLaunchFocus(
    ready,
    () => (visible ? (findInput.current ?? terminal.current?.textarea) : null),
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
    if (!ready) {
      cancelReminder();
      setStopping(false);
    }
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
        setFeedback(failureText(error, t, t("noNotify")));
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
          setFeedback(failureText(error, t, t("noNotify")));
      });
  });

  useEffect(() => {
    const element = holder.current;
    if (!element) return;
    const theme = () => {
      const style = getComputedStyle(element);
      return {
        background: style.backgroundColor,
        foreground: style.color,
        cursor: style.color,
        selectionBackground: style.getPropertyValue("--accent"),
        selectionForeground: style.getPropertyValue("--accent-foreground"),
      };
    };
    const screen = new Terminal({
      cursorBlink: true,
      scrollback: 10000,
      fontSize,
      lineHeight: 1.15,
      macOptionIsMeta: true,
      screenReaderMode: true,
      theme: theme(),
    });
    const addon = new FitAddon();
    screen.loadAddon(addon);
    const addonSearch = new SearchAddon();
    search.current = addonSearch;
    screen.loadAddon(addonSearch);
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
        if (event.type === "keydown") showFind();
        event.preventDefault();
        return false;
      }
      return true;
    });
    const appearance = new MutationObserver(() => {
      screen.options.theme = theme();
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
  }, [send, context, path, showFind]);
  useEffect(() => {
    const screen = terminal.current;
    if (screen) {
      screen.options.disableStdin = !ready;
      screen.textarea?.setAttribute("aria-label", inputLabel);
    }
  }, [inputLabel, ready, context, path, send]);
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
  const reconnect = () => {
    const screen = terminal.current;
    if (!screen) return;
    fit.current?.fit();
    lastSize.current = screen.cols + "x" + screen.rows;
    open({ width: screen.cols, height: screen.rows }, true);
  };
  const connecting = !state || state.phase === "connecting";
  const hasScreen = ready || queued.current > 0;
  const detached = state?.phase === "detached";
  const capture = (
    trigger: HTMLElement,
    label: string,
    text: string,
    at = cwd,
  ) => {
    if (!text) {
      setFeedback(t("noContent"));
      return;
    }
    snapshotTrigger.current = trigger;
    setFeedback("");
    setSnapshot({
      kind: "terminal",
      label: title + " · " + label,
      directory: at,
      text,
    });
  };
  return (
    <section aria-label={title} style={{ ...styles.pane, padding: 0 }}>
      {finder.open ? (
        <div
          style={{
            display: "flex",
            height: "var(--control-height-sm)",
            alignItems: "center",
            justifyContent: "flex-end",
          }}
        >
          <FindBar
            {...finder.bar}
            labels={{
              find: t("find"),
              previous: t("previous"),
              next: t("next"),
              close: t("closeFind"),
            }}
            query={query}
            onQueryChange={find}
            status={found ? "" : t("common.noMatches")}
            onMove={(direction) => find(query, direction === "previous")}
          />
        </div>
      ) : (
        <ContextBar
          label={t("terminalControls")}
          actions={
            <>
              {last && (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={(event) =>
                    capture(
                      event.currentTarget,
                      t("command") + " · " + t("status") + " " + last.status,
                      last.clipped
                        ? t("clipped") + "\n" + last.text
                        : last.text,
                      last.directory,
                    )
                  }
                >
                  {t("status")} {last.status}
                </Button>
              )}
              {hasScreen && (
                <Tooltip.Button
                  size="sm"
                  variant="ghost"
                  isIconOnly
                  aria-label={t("find")}
                  onClick={() => showFind()}
                >
                  <Icon glyph={Search} />
                </Tooltip.Button>
              )}
              {!ready && (
                <Button
                  ref={connectionButton}
                  size="sm"
                  variant={detached ? "primary" : "tertiary"}
                  onClick={detached ? reconnect : startNew}
                  autoFocus={visible && !state}
                  isPending={connecting}
                >
                  {connecting
                    ? t("opening")
                    : detached
                      ? t("reconnect")
                      : t("openTerminal")}
                </Button>
              )}
              {hasScreen && (
                <MoreMenu ref={actions} label={t("more") + " · " + title}>
                  <MoreMenu.Item
                    icon={FontDecrease}
                    label={t("decreaseText")}
                    disabled={fontSize <= 9}
                    closeOnClick={false}
                    onClick={() => setFontSize((n) => n - 1)}
                  />
                  <MoreMenu.Item
                    icon={FontIncrease}
                    label={t("increaseText")}
                    disabled={fontSize >= 28}
                    closeOnClick={false}
                    onClick={() => setFontSize((n) => n + 1)}
                  />
                  {ready && (
                    <MoreMenu.Item
                      icon={Unplug}
                      label={t("detach")}
                      onClick={() => send({ type: "detach" })}
                    />
                  )}
                  {ready && (
                    <MoreMenu.Item
                      icon={SquareStop}
                      label={t("close")}
                      variant="danger"
                      onAfterClose={() => setStopping(true)}
                    />
                  )}
                </MoreMenu>
              )}
            </>
          }
        >
          <ContextBar.Item
            icon={Folder}
            label={t("directory")}
            fullValue={cwd}
            value={
              (split ? title + " · " : "") +
              (workspaceLabels([cwd]).get(cwd) ?? cwd)
            }
          />
        </ContextBar>
      )}
      <DialogPresence>
        {stopping && ready && (
          <ConfirmDialog
            open
            destructive
            title={t("close") + " · " + title}
            description={t("stopProcess")}
            confirmLabel={t("close")}
            cancelLabel={t("common.cancel")}
            finalFocus={() => connectionButton.current ?? actions.current}
            onCancel={() => setStopping(false)}
            onConfirm={() => {
              setStopping(false);
              close();
            }}
          />
        )}
      </DialogPresence>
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
        <Notice
          status="danger"
          action={
            ready
              ? { label: t("common.close"), onClick: dismissError }
              : undefined
          }
        >
          {state.error}
        </Notice>
      )}
      {detached && <Notice>{t("detached")}</Notice>}
      {feedback && (
        <Notice
          status="warning"
          action={{ label: t("common.close"), onClick: () => setFeedback("") }}
        >
          {feedback}
        </Notice>
      )}
      <div
        ref={holder}
        style={{
          ...styles.terminal,
          visibility: hasScreen ? undefined : "hidden",
        }}
      />
      {hasScreen && (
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
                  description={t("rawDetail")}
                  shared={!!state.reference}
                  onShare={(enabled) => send({ type: "share", enabled })}
                  t={t}
                />
              )}
            </>
          )}
        </div>
      )}
      <Snapshot
        value={snapshot}
        trigger={snapshotTrigger}
        returnFocus={() => findInput.current ?? terminal.current?.textarea}
        dismiss={() => setSnapshot(undefined)}
        context={context}
        locale={locale}
      />
    </section>
  );
}
