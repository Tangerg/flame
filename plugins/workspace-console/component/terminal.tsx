import {
  type PluginComponentProps,
  SnapshotStatus,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import terminalCSS from "@xterm/xterm/css/xterm.css?raw";
import { Eye, TerminalSquare } from "@flame/icons/react";
import {
  Button,
  ConfirmDialog,
  DialogPresence,
  EmptyState,
  Notice,
  SplitView,
  takeFreeFocus,
  useContentVisible,
  type ViewTab,
} from "@flame/ui";
import { color, radius, room } from "@flame/ui/tokens.stylex";
import { distinctPathSuffixes } from "@flame/ui/distinct-names";
import {
  answered,
  entered,
  listed,
  NOTHING_SHOWN,
  opened,
  opening,
  refused,
  selected,
  sought,
} from "./arrangement";
import { catalogs } from "./catalogs";
import { refusalText } from "./refusals";
import { styles } from "./surface";
import { TerminalPane } from "./terminal-pane";
import { type SessionTerminal, useTerminals } from "./terminals";

const terminalStyles = `${terminalCSS}
.xterm .xterm-viewport { background-color: transparent; }
.xterm .xterm-scrollable-element > .scrollbar > .slider {
  box-sizing: border-box;
  border: 2px solid transparent;
  border-radius: ${radius.pill};
  background-clip: content-box !important;
}
.xterm {
  --vscode-scrollbar-shadow: transparent;
  text-spacing-trim: space-all;
  text-autospace: no-autospace;
}
/* With a least contrast, xterm compares inverse text with itself: gray. */
.xterm-rows .xterm-bg-257:not([class*="xterm-fg-"]) { color: ${room.ground} !important; }
`;

export function TerminalView(props: PluginComponentProps) {
  const t = useTranslator(catalogs, props.locale);
  const { sessionId, workspace } = props.context;
  return sessionId && workspace ? (
    <SessionTerminals
      key={sessionId}
      {...props}
      sessionId={sessionId}
      path={workspace.hostPath}
    />
  ) : (
    <EmptyState icon={TerminalSquare} title={t("choose")} />
  );
}

interface TerminalTab extends ViewTab {
  terminal: SessionTerminal;
}

function tabOf(terminal: SessionTerminal, t: Translate): TerminalTab {
  const isShell = terminal.kind === "shell";
  const isShared = !isShell || terminal.isShared;
  const exitCode = isShell ? undefined : terminal.exitCode;
  return {
    id: terminal.id,
    title: isShell
      ? (terminal.running ?? t("terminal") + " " + terminal.number)
      : terminal.command,
    icon: isShared ? Eye : TerminalSquare,
    description: isShared ? t("shared") : undefined,
    badge: exitCode ? (
      <span
        aria-label={t("status") + " " + exitCode}
        style={{ color: color.dangerSoftForeground }}
      >
        {exitCode}
      </span>
    ) : undefined,
    terminal,
  };
}

function SessionTerminals({
  sessionId,
  path,
  ...props
}: PluginComponentProps & { sessionId: string; path: string }) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const { reading, open, close } = useTerminals(context, sessionId);
  const [former, arrange] = useState(NOTHING_SHOWN);
  const [closing, setClosing] = useState<string>();
  const [problem, setProblem] = useState("");
  const view = useRef<HTMLElement>(null);
  const field = useRef<HTMLElement>(null);

  const tabs = reading.value?.map((terminal) => tabOf(terminal, t));
  const arrangement = tabs
    ? listed(
        former,
        tabs.map(({ id }) => id),
      )
    : former;
  if (arrangement !== former) arrange(arrangement);
  const { selection, asked, isOpening } = arrangement;

  const look = useEffectEvent((terminal: string) => {
    arrange((state) => sought(state, terminal));
    reading.reload();
    context.views?.replaceTarget?.(null);
  });
  useEffect(
    () => context.views?.subscribeTarget((terminal) => look(terminal)),
    [context.views],
  );

  async function add(beside?: string) {
    setProblem("");
    arrange(opening);
    await open(path, context.project?.id ?? "").then(
      (active) => {
        arrange((state) => opened(state, { active, beside }));
        reading.reload();
      },
      (error: unknown) => {
        arrange(refused);
        setProblem(refusalText(error, t));
      },
    );
  }
  const isLoaded = tabs !== undefined;
  const start = useEffectEvent(() => {
    if (!selection && !isOpening && !arrangement.awaited) void add();
  });
  useLayoutEffect(() => {
    if (isLoaded && visible) start();
  }, [isLoaded, visible]);

  async function end(terminal: string, onlyIdle: boolean) {
    setProblem("");
    await close(terminal, { onlyIdle }).then(
      (isBusy) => {
        if (isBusy) setClosing(terminal);
      },
      (error: unknown) => setProblem(refusalText(error, t)),
    );
  }
  async function replace(terminal: string, beside: string | undefined) {
    await add(beside);
    await end(terminal, false);
  }
  const question = tabs?.find(({ id }) => id === closing);

  return (
    <section ref={view} style={styles.pane} aria-label={t("terminal")}>
      <style>{terminalStyles}</style>
      <SnapshotStatus snapshot={reading} placeholder={null} t={t} />
      {tabs && selection && (
        <SplitView
          items={tabs}
          selection={selection}
          onSelectionChange={(next) =>
            arrange((state) => selected(state, next))
          }
          onOpen={(id) => arrange((state) => entered(state, id))}
          label={t("terminal")}
          allLabel={t("allTerminals")}
          splitLabel={t("split")}
          singleLabel={t("single")}
          closeLabel={(name) => t("closeNamed", { name })}
          onClose={(id) => void end(id, true)}
          add={{ label: t("newTerminal"), onAdd: (beside) => void add(beside) }}
        >
          {({ id, title, terminal }) => (
            <TerminalPane
              {...props}
              terminal={terminal}
              title={title}
              isActive={id === selection.active}
              isAsked={id === asked}
              onAnswered={() => arrange(answered)}
              onReplace={() => void replace(id, selection.beside)}
              view={view}
              field={field}
            />
          )}
        </SplitView>
      )}
      {tabs && !selection && !isOpening && (
        <div style={styles.start}>
          <EmptyState
            icon={TerminalSquare}
            title={distinctPathSuffixes([path]).get(path) ?? path}
            style={{ marginBlock: "auto" }}
            action={
              <Button
                // A terminal that is gone has left the focus to nobody.
                ref={(button) => {
                  takeFreeFocus(button);
                }}
                variant="primary"
                onClick={() => void add()}
              >
                {t("openTerminal")}
              </Button>
            }
          />
        </div>
      )}
      {problem && (
        <Notice
          status="danger"
          dismiss={{
            label: t("common.close"),
            onClick() {
              setProblem("");
              field.current?.focus({ preventScroll: true });
            },
          }}
        >
          {problem}
        </Notice>
      )}
      <DialogPresence>
        {question && (
          <ConfirmDialog
            open
            destructive
            title={t("closeQuestion", { name: question.title })}
            description={t("closeDetail")}
            confirmLabel={t("closeTerminal")}
            cancelLabel={t("common.cancel")}
            finalFocus={() => field.current ?? false}
            onCancel={() => setClosing(undefined)}
            onConfirm={() => {
              setClosing(undefined);
              void end(question.id, false);
            }}
          />
        )}
      </DialogPresence>
    </section>
  );
}
