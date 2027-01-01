import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import * as stylex from "@stylexjs/stylex";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import {
  Eye,
  Folder,
  FontDecrease,
  FontIncrease,
  Search,
  SquareStop,
  Unplug,
} from "@flame/icons/react";
import {
  bequeathFocus,
  Button,
  ConfirmDialog,
  ContextBar,
  DialogPresence,
  FindBar,
  Icon,
  Metadata,
  MoreMenu,
  Notice,
  Tooltip,
  useContentVisible,
  useFindBar,
  vocab,
} from "@flame/ui";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import type { AgentTerminal } from "./agent-terminals";
import { catalogs } from "./catalogs";
import { type Size, useConsoleChannel } from "./channel";
import { useCompletionReminder } from "./reminder";
import { Snapshot, type TerminalCapture } from "./snapshot";
import { sendText, styles, useLaunchFocus } from "./surface";
import {
  type CommandResult,
  localAddresses,
  openScreen,
  screenText,
  type TerminalScreen,
} from "./terminal-screen";
import { TerminalTools } from "./terminal-tools";

/** What the tabs keep about a shell of the reader. */
export interface OwnTerminal {
  last?: CommandResult;
  setLast(value: CommandResult): void;
  /** Puts a new shell in the place of this one. */
  restart(): void;
}

/**
 * One terminal of the Dock. The reader can type in all of them. A shell of the
 * reader lives with its pane, while the agent's program only shows itself here.
 */
export function TerminalPane({
  context,
  locale,
  path,
  title,
  split,
  agent,
  own,
}: PluginComponentProps & {
  /** Where the program started. */
  path: string;
  title: string;
  split: boolean;
} & (
    | { agent: AgentTerminal; own?: undefined }
    | { own: OwnTerminal; agent?: undefined }
  )) {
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
  const [drawn, setDrawn] = useState(false);
  const queued = useRef(0);
  const written = useRef(0);
  const holder = useRef<HTMLDivElement>(null);
  const screen = useRef<TerminalScreen | null>(null);
  const finder = useFindBar({
    returnFocus: () => screen.current?.terminal.focus(),
  });
  const {
    show: showFind,
    bar: { inputRef: findInput },
  } = finder;
  const { state, send, open, close, dismissError } = useConsoleChannel(
    context,
    { surface: "terminal", terminal: agent?.id },
    (message) => {
      const terminal = screen.current?.terminal;
      if (!terminal) return;
      if (message.type === "screen") {
        const { seq, width, height } = message;
        if (terminal.cols !== width || terminal.rows !== height) {
          terminal.resize(width, height);
        }
        terminal.write(message.data, () => send({ type: "ack", seq }));
        setDrawn(true);
      } else if (message.type === "output") {
        const { seq } = message;
        if (seq <= queued.current) {
          if (seq <= written.current) send({ type: "ack", seq });
          return;
        }
        if (seq !== queued.current + 1) {
          throw new Error("terminal output sequence was interrupted");
        }
        queued.current = seq;
        terminal.write(
          Uint8Array.from(atob(message.data), (byte) => byte.charCodeAt(0)),
          () => {
            written.current = seq;
            send({ type: "ack", seq });
          },
        );
        setDrawn(true);
      }
    },
    t,
  );
  const ready = state?.phase === "ready";
  const actions = useRef<HTMLButtonElement>(null);
  const connectionButton = useRef<HTMLButtonElement>(null);
  const inputLabel = t("input") + " · " + title;
  useLaunchFocus(
    // What the agent opens must not catch what someone types elsewhere.
    ready && !agent,
    () =>
      visible ? (findInput.current ?? screen.current?.terminal.textarea) : null,
    connectionButton,
  );
  const reminder = useCompletionReminder(context, ready, setFeedback, t);
  useEffect(() => {
    if (!ready) setStopping(false);
  }, [ready]);
  const completed = useEffectEvent((result: CommandResult) => {
    own?.setLast(result);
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

  /** What fits in the pane, and what the program was told last. */
  const room = useRef<Size>(undefined);
  const told = useRef<Size>(undefined);
  function connect(reconnect = false) {
    if (!room.current) return;
    told.current = room.current;
    open(room.current, reconnect);
  }
  /** Whoever works with a program decides its size. */
  function claimSize() {
    const size = room.current;
    const terminal = screen.current?.terminal;
    if (
      size &&
      terminal &&
      (terminal.cols !== size.width || terminal.rows !== size.height)
    ) {
      send({ type: "resize", ...size });
    }
  }
  const measure = useEffectEvent(() => {
    if (!screen.current) return;
    const { terminal, fit } = screen.current;
    if (terminal.options.fontSize !== fontSize) {
      terminal.options.fontSize = fontSize;
    }
    const size = fit.proposeDimensions();
    // The Dock can briefly lay out a retained pane at its collapsed width.
    // Resizing to the addon's minimum would reflow the live terminal buffer.
    if (!size || size.cols <= 2 || size.rows <= 1) return;
    // The agent's terminal gets its new size with the next picture.
    if (!agent) fit.fit();
    const isFirst = !room.current;
    if (
      room.current?.width !== size.cols ||
      room.current.height !== size.rows
    ) {
      room.current = { width: size.cols, height: size.rows };
    }
    if (isFirst) {
      connect();
    } else if (
      ready &&
      told.current !== room.current &&
      send({ type: "resize", ...room.current })
    ) {
      told.current = room.current;
    }
  });
  useEffect(() => {
    const element = holder.current;
    if (!element || !visible) return;
    const observer = new ResizeObserver(() => measure());
    observer.observe(element);
    return () => observer.disconnect();
  }, [visible, ready, fontSize]);

  function find(value: string, previous = false) {
    setQuery(value);
    const search = screen.current?.search;
    const match = previous
      ? search?.findPrevious(value)
      : search?.findNext(value);
    setFound(!value || !!match);
  }
  const connecting = !state || state.phase === "connecting";
  const hasScreen = ready || drawn;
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
  const last = own?.last;
  const exitCode = agent ? agent.exitCode : state?.exitCode;
  const name = split ? title + " · " : "";
  return (
    <section
      ref={bequeathFocus}
      aria-label={title}
      style={{ ...styles.pane, padding: 0 }}
    >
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
              {exitCode !== undefined ? (
                <Metadata>
                  {t("status")} {exitCode}
                </Metadata>
              ) : (
                last && (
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
                )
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
              {own && !ready && (
                <Button
                  ref={connectionButton}
                  size="sm"
                  variant={detached ? "primary" : "tertiary"}
                  onClick={detached ? () => connect(true) : own.restart}
                  autoFocus={visible && !state}
                  isPending={connecting}
                  {...stylex.props(connecting && vocab.appearLate)}
                >
                  {connecting
                    ? t("opening")
                    : detached
                      ? t("reconnect")
                      : t("openTerminal")}
                </Button>
              )}
              {agent && !ready && state?.error && (
                <Button
                  size="sm"
                  variant="primary"
                  onClick={() => {
                    screen.current?.terminal.focus();
                    connect();
                  }}
                >
                  {t("reconnect")}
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
                  {own && ready && (
                    <MoreMenu.Item
                      icon={Unplug}
                      label={t("detach")}
                      onClick={() => send({ type: "detach" })}
                    />
                  )}
                  {own && ready && (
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
          {agent ? (
            <ContextBar.Item
              icon={Eye}
              label={title}
              value={name + t("shared")}
            />
          ) : (
            <ContextBar.Item
              icon={Folder}
              label={t("directory")}
              fullValue={cwd}
              value={name + (workspaceLabels([cwd]).get(cwd) ?? cwd)}
            />
          )}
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
        onFocus={agent && claimSize}
        style={{
          ...styles.terminal,
          // Another client can have made the agent's terminal larger than this.
          overflow: agent ? "auto" : "hidden",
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
            own && ready && context.composer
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
