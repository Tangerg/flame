import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { Snapshot, type TerminalCapture } from "./snapshot";
import { styles, sendText, useLaunchFocus } from "./surface";
import { catalogs } from "./catalogs";
import { useCompletionReminder } from "./reminder";
import {
  type CommandResult,
  localAddresses,
  openScreen,
  screenText,
  type TerminalScreen,
} from "./terminal-screen";
import { TerminalTools } from "./terminal-tools";
import terminalCSS from "@xterm/xterm/css/xterm.css?raw";
import {
  Folder,
  FontDecrease,
  FontIncrease,
  Pencil,
  Search,
  SquareStop,
  TerminalSquare,
  Unplug,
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
import { color } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useConsoleChannel } from "./channel";

const terminalStyles = `${terminalCSS}
.xterm { text-spacing-trim: space-all; text-autospace: no-autospace; }
`;

export function TerminalView(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  if (!context.sessionId || !context.workspace) {
    return <EmptyState icon={TerminalSquare} title={t("choose")} />;
  }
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
  const [query, setQuery] = useState("");
  const [found, setFound] = useState(true);
  const [selected, setSelected] = useState(false);
  const snapshotTrigger = useRef<HTMLElement>(null);
  const [snapshot, setSnapshot] = useState<TerminalCapture>();
  const [stopping, setStopping] = useState(false);
  const [feedback, setFeedback] = useState("");
  const [fontSize, setFontSize] = useState(13);
  const queued = useRef(0);
  const written = useRef(0);
  const initial = useRef(true);
  const holder = useRef<HTMLDivElement>(null);
  const screen = useRef<TerminalScreen | null>(null);
  const finder = useFindBar({
    returnFocus: () => screen.current?.terminal.focus(),
  });
  const {
    show: showFind,
    bar: { inputRef: findInput },
  } = finder;
  const lastSize = useRef<string>("");
  const { state, send, open, close, dismissError } = useConsoleChannel(
    context,
    "terminal",
    (message) => {
      if (message.type === "output" && screen.current) {
        const seq = message.seq;
        if (seq <= queued.current) {
          if (seq <= written.current) send({ type: "ack", seq });
          return;
        }
        if (seq !== queued.current + 1) {
          throw new Error("terminal output sequence was interrupted");
        }
        queued.current = seq;
        screen.current.terminal.write(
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
    () =>
      visible ? (findInput.current ?? screen.current?.terminal.textarea) : null,
    connectionButton,
  );
  const reminder = useCompletionReminder(context, ready, setFeedback, t);
  useEffect(() => {
    if (!ready) setStopping(false);
  }, [ready]);
  const completed = useEffectEvent((result: CommandResult) => {
    setLast(result);
    if (result.status) setFailure(result);
    reminder.remind(result.status);
  });

  useEffect(() => {
    if (!holder.current) return;
    const opened = openScreen(holder.current, {
      context,
      root: path,
      fontSize,
      onInput: (data) =>
        sendText(data, (chunk) => send({ type: "input", data: chunk })),
      onSelection: setSelected,
      onFind: showFind,
      onIntegrated: () => setIntegrated(true),
      onDirectory: setCwd,
      onCompleted: completed,
    });
    screen.current = opened;
    return () => {
      opened.dispose();
      screen.current = null;
    };
  }, [send, context, path, showFind]);
  useEffect(() => {
    const terminal = screen.current?.terminal;
    if (terminal) {
      terminal.options.disableStdin = !ready;
      terminal.textarea?.setAttribute("aria-label", inputLabel);
    }
  }, [inputLabel, ready, context, path, send]);
  useEffect(() => {
    const element = holder.current;
    if (!element || !visible) return;
    const resize = () => {
      if (!screen.current) return;
      const { terminal, fit } = screen.current;
      const size = fit.proposeDimensions();
      // The Dock can briefly lay out a retained pane at its collapsed width.
      // Resizing to the addon's minimum would reflow the live terminal buffer.
      if (!size || size.cols <= 2 || size.rows <= 1) return;
      if (terminal.options.fontSize !== fontSize) {
        terminal.options.fontSize = fontSize;
      }
      fit.fit();
      if (initial.current) {
        initial.current = false;
        open({ width: terminal.cols, height: terminal.rows });
      }
      if (!ready) return;
      const signature = terminal.cols + "x" + terminal.rows;
      if (
        lastSize.current !== signature &&
        send({ type: "resize", width: terminal.cols, height: terminal.rows })
      ) {
        lastSize.current = signature;
      }
    };
    const observer = new ResizeObserver(resize);
    observer.observe(element);
    return () => observer.disconnect();
  }, [visible, ready, send, fontSize]);

  function find(value: string, previous = false) {
    setQuery(value);
    const search = screen.current?.search;
    const match = previous
      ? search?.findPrevious(value)
      : search?.findNext(value);
    setFound(!value || !!match);
  }
  function reconnect() {
    if (!screen.current) return;
    const { terminal, fit } = screen.current;
    fit.fit();
    lastSize.current = terminal.cols + "x" + terminal.rows;
    open({ width: terminal.cols, height: terminal.rows }, true);
  }
  const connecting = !state || state.phase === "connecting";
  const hasScreen = ready || queued.current > 0;
  const detached = state?.phase === "detached";
  function capture(
    trigger: HTMLElement,
    label: string,
    text: string,
    at = cwd,
  ) {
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
  }
  function jump(trigger: HTMLElement, result: CommandResult) {
    const terminal = screen.current?.terminal;
    if (!terminal) return;
    if (result.marker.isDisposed || terminal.buffer.active.type !== "normal") {
      capture(
        trigger,
        t("status") + " " + result.status,
        result.text,
        result.directory,
      );
    } else {
      terminal.scrollToLine(result.marker.line);
      terminal.focus();
    }
  }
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
        <TerminalTools
          reminder={ready && integrated ? reminder : undefined}
          links={
            context.views && {
              isShown: !!origins,
              onShow: (shown) =>
                setOrigins(
                  shown && screen.current
                    ? localAddresses(screen.current.terminal)
                    : undefined,
                ),
            }
          }
          onJump={failure && ((trigger) => jump(trigger, failure))}
          capture={
            context.composer && {
              hasSelection: selected,
              onSelection: (trigger) =>
                capture(
                  trigger,
                  t("selection"),
                  screen.current?.terminal.getSelection() ?? "",
                ),
              onScreen: (trigger) => {
                if (screen.current) {
                  capture(
                    trigger,
                    t("screen"),
                    screenText(screen.current.terminal),
                  );
                }
              },
            }
          }
          share={
            ready && context.composer
              ? {
                  isShared: !!state.reference,
                  onShare: (enabled) => send({ type: "share", enabled }),
                }
              : undefined
          }
          t={t}
        />
      )}
      <Snapshot
        value={snapshot}
        trigger={snapshotTrigger}
        returnFocus={() =>
          findInput.current ?? screen.current?.terminal.textarea
        }
        dismiss={() => setSnapshot(undefined)}
        context={context}
        locale={locale}
      />
    </section>
  );
}
