import {
  failureText,
  type PluginComponentProps,
  SnapshotStatus,
  useTranslator,
} from "@flame/component-sdk";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import terminalCSS from "@xterm/xterm/css/xterm.css?raw";
import { Pencil, TerminalSquare, X } from "@flame/icons/react";
import {
  LimitedTextField,
  Button,
  ConfirmDialog,
  DialogPresence,
  EmptyState,
  FormDialog,
  MoreMenu,
  Notice,
  SplitView,
  type SplitSelection,
} from "@flame/ui";
import { color, surface } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useAgentTerminals } from "./agent-terminals";
import { catalogs } from "./catalogs";
import { styles } from "./surface";
import { TerminalPane } from "./terminal-pane";
import type { CommandResult } from "./terminal-screen";

const terminalStyles = `${terminalCSS}
.xterm { text-spacing-trim: space-all; text-autospace: no-autospace; }
/* Where a contrast is asked for, xterm compares inverse text with itself and turns it gray. */
.xterm-rows .xterm-bg-257:not([class*="xterm-fg-"]) { color: ${surface.canvas} !important; }
`;

export function TerminalView(props: PluginComponentProps) {
  const t = useTranslator(catalogs, props.locale);
  const { sessionId, workspace } = props.context;
  if (!sessionId || !workspace) {
    return <EmptyState icon={TerminalSquare} title={t("choose")} />;
  }
  const path = workspace.hostPath;
  return (
    <TerminalTabs
      key={JSON.stringify([sessionId, path])}
      {...props}
      sessionId={sessionId}
      path={path}
    />
  );
}

/** A terminal that the reader opened. */
interface OwnTab {
  value: string;
  name?: string;
  /** Counts the shells that ran in this place. */
  process: number;
  last?: CommandResult;
}

/** Tabs keep their places, and a new one comes last. */
function arrange(order: readonly string[], open: readonly string[]) {
  return [
    ...order.filter((value) => open.includes(value)),
    ...open.filter((value) => !order.includes(value)),
  ];
}

/** What is shown stays until it is gone. */
function settle(
  selection: SplitSelection | undefined,
  tabs: readonly { value: string }[],
): SplitSelection | undefined {
  const isOpen = (value: string | undefined) =>
    tabs.some((tab) => tab.value === value);
  const active = selection?.active;
  const beside = selection?.beside;
  if (active !== undefined && isOpen(active)) {
    return beside === undefined || isOpen(beside) ? selection : { active };
  }
  const next =
    beside !== undefined && isOpen(beside) ? beside : tabs.at(-1)?.value;
  return next === undefined ? undefined : { active: next };
}

/** The terminal that someone asked to see in another view. */
interface Sought {
  terminal: string;
  /** The list from before, which may not know the terminal yet. */
  before: unknown;
}

/** A question about one tab, which goes when the tab does. */
interface TabDialog {
  kind: "rename" | "close";
  value: string;
  isPending?: boolean;
  problem?: string;
}

function TerminalTabs({
  sessionId,
  ...props
}: PluginComponentProps & { sessionId: string; path: string }) {
  const { context, locale, path } = props;
  const t = useTranslator(catalogs, locale);
  const { reading, close } = useAgentTerminals(context, sessionId);
  const [own, setOwn] = useState<readonly OwnTab[]>([]);
  const [order, setOrder] = useState<readonly string[]>([]);
  const [chosen, select] = useState<SplitSelection>();
  const [sought, seek] = useState<Sought>();
  const [dialog, setDialog] = useState<TabDialog>();
  const [name, setName] = useState("");
  const menu = useRef<HTMLButtonElement>(null);
  const start = useRef<HTMLButtonElement>(null);

  const open = [
    ...(reading.value ?? []).map((agent) => ({
      value: agent.id,
      label: agent.command,
      status: agent.exitCode,
      agent,
      own: undefined,
    })),
    ...own.map((tab) => ({
      value: tab.value,
      label: tab.name ?? t("terminal") + " " + tab.value,
      status: tab.last?.status,
      agent: undefined,
      own: tab,
    })),
  ];
  const places = arrange(
    order,
    open.map((tab) => tab.value),
  );
  if (places.join() !== order.join()) setOrder(places);
  const tabs = places.map((value) => open.find((tab) => tab.value === value)!);
  const selection = settle(chosen, tabs);
  if (selection !== chosen) select(selection);

  const look = useEffectEvent((terminal: string) => {
    seek({ terminal, before: reading.value });
    reading.reload();
    context.views?.replaceTarget?.(null);
  });
  useEffect(
    () => context.views?.subscribeTarget((terminal) => look(terminal)),
    [context.views],
  );
  if (sought && reading.value) {
    const isOpen = tabs.some((tab) => tab.value === sought.terminal);
    if (isOpen || reading.value !== sought.before) seek(undefined);
    if (isOpen && selection?.beside !== sought.terminal) {
      select({ active: sought.terminal, beside: selection?.beside });
    }
  }

  function add() {
    const value = String(Math.max(0, ...own.map((tab) => +tab.value)) + 1);
    setOwn((items) => [...items, { value, process: 1 }]);
    return value;
  }
  function change(value: string, next: (tab: OwnTab) => OwnTab) {
    setOwn((items) =>
      items.map((tab) => (tab.value === value ? next(tab) : tab)),
    );
  }

  const subject = dialog && tabs.find((tab) => tab.value === dialog.value);
  if (dialog && !subject) setDialog(undefined);

  function remove(value: string, isOwn: boolean) {
    const index = tabs.findIndex((tab) => tab.value === value);
    const next = (tabs[index + 1] ?? tabs[index - 1])?.value;
    const moveOn = () =>
      select((shown) => {
        if (shown?.active !== value) return shown;
        const active = shown.beside ?? next;
        return active === undefined ? undefined : { active };
      });
    if (isOwn) {
      setOwn((items) => items.filter((tab) => tab.value !== value));
      moveOn();
      return;
    }
    // The question stays until the list no longer has the terminal.
    setDialog({ kind: "close", value, isPending: true });
    void close(value).then(moveOn, (error: unknown) =>
      setDialog({ kind: "close", value, problem: failureText(error, t) }),
    );
  }

  const current =
    selection && tabs.find((tab) => tab.value === selection.active);
  return (
    <section style={styles.pane} aria-label={t("terminal")}>
      <style>{terminalStyles}</style>
      <SnapshotStatus snapshot={reading} placeholder={null} t={t} />
      {current ? (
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
            detail: tab.status ? (
              <span
                aria-label={t("status") + " " + tab.status}
                style={{ color: color.dangerSoftForeground }}
              >
                {tab.status}
              </span>
            ) : undefined,
          }))}
          actions={
            <MoreMenu
              ref={menu}
              label={t("tabActions") + " · " + current.label}
            >
              {current.own && (
                <MoreMenu.Item
                  label={t("rename")}
                  icon={Pencil}
                  onAfterClose={() => {
                    setName(current.label);
                    setDialog({ kind: "rename", value: current.value });
                  }}
                />
              )}
              <MoreMenu.Item
                label={t("remove")}
                icon={X}
                variant="danger"
                onAfterClose={() =>
                  setDialog({ kind: "close", value: current.value })
                }
              />
            </MoreMenu>
          }
        >
          {(tab) =>
            tab.own ? (
              <TerminalPane
                key={tab.own.process}
                {...props}
                title={tab.label}
                split={!!selection.beside}
                own={{
                  last: tab.own.last,
                  setLast: (last) =>
                    change(tab.value, (item) => ({ ...item, last })),
                  restart: () =>
                    change(tab.value, ({ process, ...item }) => ({
                      ...item,
                      process: process + 1,
                      last: undefined,
                    })),
                }}
              />
            ) : (
              <TerminalPane
                {...props}
                path={tab.agent.directory}
                title={tab.label}
                split={!!selection.beside}
                agent={tab.agent}
              />
            )
          }
        </SplitView>
      ) : (
        (reading.value || reading.error !== undefined) && (
          <div style={styles.start}>
            <EmptyState
              icon={TerminalSquare}
              title={workspaceLabels([path]).get(path) ?? path}
              style={{ marginBlock: "auto" }}
              action={
                <Button
                  ref={start}
                  variant="primary"
                  onClick={() => select({ active: add() })}
                >
                  {t("openTerminal")}
                </Button>
              }
            />
          </div>
        )
      )}
      <DialogPresence>
        {subject && dialog.kind === "rename" && (
          <FormDialog
            open
            title={t("rename")}
            size="sm"
            submitLabel={t("common.save")}
            cancelLabel={t("common.cancel")}
            finalFocus={menu}
            onClose={() => setDialog(undefined)}
            onSubmit={() => {
              change(subject.value, (tab) => ({
                ...tab,
                name: name.trim() || undefined,
              }));
              setDialog(undefined);
            }}
          >
            <LimitedTextField
              limitLabel={t("common.textLimit")}
              label={t("name")}
              value={name}
              onValueChange={setName}
              maxLength={60}
            />
          </FormDialog>
        )}
        {subject && dialog.kind === "close" && (
          <ConfirmDialog
            open
            destructive
            title={t("remove") + " · " + subject.label}
            description={t("stopTab")}
            confirmLabel={t("remove")}
            cancelLabel={t("common.cancel")}
            isPending={dialog.isPending}
            feedback={
              dialog.problem && (
                <Notice status="danger">{dialog.problem}</Notice>
              )
            }
            finalFocus={() => menu.current ?? start.current}
            onCancel={() => setDialog(undefined)}
            onConfirm={() => remove(subject.value, !!subject.own)}
          />
        )}
      </DialogPresence>
    </section>
  );
}
