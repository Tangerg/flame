import {
  type PluginComponentProps,
  settingsAction,
  useTranslator,
} from "@flame/component-sdk";
import * as stylex from "@stylexjs/stylex";
import {
  type RefObject,
  useEffect,
  useEffectEvent,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { Bell, Search } from "@flame/icons/react";
import {
  bequeathFocus,
  Button,
  FindBar,
  findKeyLabel,
  Icon,
  MoreMenu,
  Notice,
  SplitView,
  Tooltip,
  useContentVisible,
  useFindBar,
  vocab,
} from "@flame/ui";
import { catalogs } from "./catalogs";
import { type Size, useConsoleChannel } from "./channel";
import { useCompletionReminder } from "./reminder";
import type { LinkTarget } from "./screen-links";
import { sendText, styles } from "./surface";
import { AttachMenu, ScreenItems } from "./terminal-actions";
import { type Found, TerminalScreen } from "./terminal-screen";
import type { SessionTerminal } from "./terminals";

/** How long a program that ended may still be on its way out of the list. */
const LEAVING_MS = 300;

/** One terminal. Its program runs on without it. */
export function TerminalPane({
  context,
  locale,
  terminal,
  title,
  isActive,
  isAsked,
  onAnswered,
  onReplace,
  view: viewRef,
  field: fieldRef,
}: PluginComponentProps & {
  terminal: SessionTerminal;
  title: string;
  /** The reader works with this one of the terminals in sight. */
  isActive: boolean;
  /** The reader wants to type here at once. */
  isAsked: boolean;
  onAnswered(): void;
  /** Opens another terminal in the place of this one. */
  onReplace(): void;
  /** Everything around the terminals that belongs to them. */
  view: RefObject<HTMLElement | null>;
  /** Where the reader types, in the active terminal. */
  field: RefObject<HTMLElement | null>;
}) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const stageRef = useRef<HTMLDivElement>(null);
  const holderRef = useRef<HTMLDivElement>(null);
  const [screen, setScreen] = useState<TerminalScreen>();
  const [room, setRoom] = useState<Size>();
  const [isShown, setShown] = useState(false);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<Found>();
  const [problem, setProblem] = useState("");
  const [isLeft, setLeft] = useState(false);
  const isShell = terminal.kind === "shell";

  const reminder = useCompletionReminder(context, setProblem, t);
  const { state, send, open, dismissError } = useConsoleChannel(
    context,
    {
      terminal: terminal.id,
      explain({ code }, isReady) {
        if (code === "surface_unavailable") return t("closed");
        return t(isReady ? "inputFailed" : "terminalFailed");
      },
      refer: (name) => ({
        label: t("live", { name: title }),
        text: `The user shared their live terminal in the Dock. Load workspace_console_read_terminal with search_tools if needed, then call it with terminal ${name}.`,
      }),
      receive(event, answer) {
        if (event.type === "output") {
          const { seq } = event;
          screen?.write(event, () => answer({ type: "ack", seq }));
        } else if (event.type === "ready") {
          screen?.goLive(() => setShown(true));
        } else if (event.type === "exit") {
          screen?.end();
          reminder.remind(event.exitCode);
        }
      },
    },
    t,
  );
  const phase = state?.phase;
  const exitCode = state?.exitCode;

  const focusField = () => screen?.field?.focus({ preventScroll: true });
  const finder = useFindBar({ returnFocus: focusField });
  const { show: showFind, open: isFinding } = finder;

  const type = useEffectEvent((data: string) =>
    sendText(data, (chunk) => send({ type: "input", data: chunk })),
  );
  const commandEnded = useEffectEvent((status: number) =>
    reminder.remind(status),
  );
  const follow = useEffectEvent((target: LinkTarget) => {
    const { views, workspace, workspaceFiles } = context;
    const origin = holderRef.current;
    if (!origin) return;
    if (target.kind === "page") {
      return views && (() => views.open("browser", target.href, origin));
    }
    const root = workspace?.hostPath + "/";
    if (!workspaceFiles || !target.path.startsWith(root)) return;
    const path = target.path.slice(root.length);
    return () =>
      workspaceFiles.open(
        path,
        origin,
        () => {
          focusField();
          return origin.contains(origin.ownerDocument.activeElement);
        },
        target.line,
      );
  });
  const { directory } = terminal;
  useLayoutEffect(() => {
    const opened = new TerminalScreen(holderRef.current!, directory, {
      onInput: (data) => type(data),
      onRoom: setRoom,
      onFind: () => showFind(),
      onFound: setFound,
      onCommandEnd: (status) => commandEnded(status),
      follow: (target) => follow(target),
    });
    setScreen(opened);
    return () => opened.dispose();
  }, [directory, showFind]);

  const label = t("input") + " · " + title;
  useEffect(() => screen?.name(label), [screen, label]);

  const fit = useEffectEvent((size: Size) => {
    if (state) {
      send({ type: "resize", ...size });
    } else {
      open(size);
    }
  });
  useEffect(() => {
    if (room) fit(room);
  }, [room, phase]);

  const search = useEffectEvent(() => {
    if (query) screen?.find(query, "previous");
  });
  useEffect(() => {
    if (!screen || !isFinding) return;
    search();
    return () => screen.stopFinding();
  }, [screen, isFinding]);

  useEffect(() => {
    if (exitCode === undefined) return;
    const leaving = setTimeout(() => setLeft(true), LEAVING_MS);
    return () => {
      clearTimeout(leaving);
      setLeft(false);
    };
  }, [exitCode]);

  const takeFocus = useEffectEvent(() => {
    const field = screen?.field;
    const view = viewRef.current;
    if (isAsked) onAnswered();
    if (!field || !view) return;
    const active = field.ownerDocument.activeElement;
    if (!active || stageRef.current?.contains(active)) return;
    const isInside = view.contains(active);
    const isNear = isInside || active.contains(view);
    const isFree = isNear && !(isInside && active.matches(":focus-visible"));
    if (isAsked ? isNear : isShell && isFree) {
      field.focus({ preventScroll: true });
    }
  });
  const isInSight = isShown && visible && isActive;
  useLayoutEffect(() => {
    if (isInSight) takeFocus();
  }, [isInSight, isAsked]);
  const { composer, views } = context;
  useLayoutEffect(() => {
    const field = isInSight && isShell && screen?.field;
    if (field) return views?.focusWhenOpened(field);
  }, [isInSight, isShell, screen, views]);
  useImperativeHandle<HTMLElement | null, HTMLElement | null>(
    isActive ? fieldRef : undefined,
    () => screen?.field ?? null,
    [screen, isShown],
  );

  function connect() {
    if (!room) return;
    reminder.cancel();
    open(room);
    focusField();
  }
  const closing = (close: () => void) => ({
    label: t("common.close"),
    onClick() {
      close();
      focusField();
    },
  });
  return (
    <section ref={bequeathFocus} aria-label={title} style={styles.terminal}>
      {screen && (
        <SplitView.Actions>
          {reminder.isArmed && (
            <Tooltip.Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("waiting")}
              onClick={() => {
                reminder.cancel();
                focusField();
              }}
            >
              <Icon glyph={Bell} />
            </Tooltip.Button>
          )}
          {composer && (
            <AttachMenu
              title={title}
              screen={screen}
              field={fieldRef}
              onAttach={(reference) => {
                if (composer.addReference(reference)) return;
                setProblem(t("composerUnavailable"));
                focusField();
              }}
              share={
                isShell && phase === "ready"
                  ? {
                      isShared: terminal.isShared,
                      onShare: (enabled) => send({ type: "share", enabled }),
                    }
                  : undefined
              }
              t={t}
            />
          )}
          <MoreMenu label={t("more")} origin={{ field: fieldRef }}>
            <MoreMenu.Item
              icon={Search}
              label={t("find")}
              shortcut={findKeyLabel()}
              onAfterClose={() => showFind()}
            />
            <ScreenItems
              screen={screen}
              isProgram={!isShell}
              onRemind={
                phase === "ready" && !reminder.isArmed
                  ? () => {
                      reminder.arm();
                      focusField();
                    }
                  : undefined
              }
              onReveal={(line) => {
                screen.reveal(line);
                focusField();
              }}
              onOpen={
                views &&
                ((address, opener) => views.open("browser", address, opener))
              }
              t={t}
            />
          </MoreMenu>
        </SplitView.Actions>
      )}
      <div ref={stageRef} style={styles.stage}>
        <div
          ref={holderRef}
          onFocus={() => room && send({ type: "resize", ...room })}
          style={{ height: "100%", visibility: isShown ? undefined : "hidden" }}
        />
        {!isShown && phase !== "closed" && (
          <p
            role="status"
            {...stylex.props(vocab.appearLate)}
            style={styles.wait}
          >
            {t("opening")}
          </p>
        )}
        {isFinding && (
          <div style={styles.finder}>
            <FindBar
              {...finder.bar}
              labels={{
                find: t("find"),
                previous: t("previous"),
                next: t("next"),
                close: t("closeFind"),
              }}
              query={query}
              onQueryChange={(value) => {
                setQuery(value);
                setFound(undefined);
                screen?.find(value, "previous");
              }}
              enterLeads="up"
              onMove={(direction) => screen?.find(query, direction)}
              {...placeOf(found, t("common.noMatches"))}
            />
          </div>
        )}
      </div>
      {isLeft && exitCode !== undefined && (
        <div role="status" style={styles.ended}>
          {t("ended") + " · " + t("status") + " " + exitCode}
          {isShell && (
            <Button size="sm" variant="tertiary" onClick={onReplace}>
              {t("openTerminal")}
            </Button>
          )}
        </div>
      )}
      {state?.error && (
        <Notice
          status="danger"
          {...(phase === "ready"
            ? { dismiss: closing(dismissError) }
            : {
                action: {
                  label: t(isShown ? "reconnect" : "common.retry"),
                  onClick: connect,
                },
              })}
        >
          {state.error}
        </Notice>
      )}
      {reminder.isRefused && (
        <Notice
          status="warning"
          action={settingsAction(context, "notifications", t)}
          dismiss={closing(reminder.cancel)}
        >
          {t("noNotify")}
        </Notice>
      )}
      {problem && (
        <Notice status="warning" dismiss={closing(() => setProblem(""))}>
          {problem}
        </Notice>
      )}
    </section>
  );
}

function placeOf(found: Found | undefined, none: string) {
  if (!found) return { status: "" };
  const { current, total } = found;
  if (total === 0) return { status: none };
  return current === undefined ? { status: total + "+" } : { current, total };
}
