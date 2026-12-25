import * as stylex from "@stylexjs/stylex";
import {
  useEffect,
  useEffectEvent,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  defineComponent,
  type Translate,
  type WorkbenchContext,
  useTranslator,
} from "@flame/component-sdk";
import type { MCPServer } from "@flame/runtime-client/wire";
import { ChevronDown, Plus, Server } from "@flame/icons/react";
import {
  Button,
  ButtonGroup,
  ConfirmDialog,
  DialogPresence,
  Dropdown,
  EmptyState,
  FilterBar,
  Icon,
  PanelSection,
  PinnedList,
  RecordGroup,
  SearchField,
  useFocusReturn,
  vocab,
  SkeletonList,
} from "@flame/ui";
import { CommandFeedback, ReadFailure } from "./feedback";
import { ImportDialog } from "./importDialog";
import { directoryTarget } from "./model";
import { ServerDialog } from "./serverDialog";
import { ServerRow, type ServerTask } from "./serverRow";
import { editorKey, IMPORT, MCPSettings } from "./settings";

import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export const MCPServers = defineComponent((source) => {
  const settings = new MCPSettings(source);
  return function MCPSettingsView({ context, locale }) {
    return (
      <McpServersPane context={context} locale={locale} settings={settings} />
    );
  };
});

type Task =
  { kind: "add" | "import" } | { kind: ServerTask; server: MCPServer };

const taskKey = (task: Task | undefined) => {
  if (!task) return undefined;
  if ("server" in task) return editorKey(task.server.id);
  return task.kind === "add" ? editorKey() : IMPORT;
};

const describes = (server: MCPServer, query: string) => {
  const { name, description, connection } = server;
  const address =
    connection.transport === "http"
      ? connection.url
      : connection.executable.label;
  return [name, description, address].join("\n").toLowerCase().includes(query);
};

function AddServer({
  onAdd,
  onImport,
  t,
}: {
  onAdd(opener: HTMLElement): void;
  onImport(opener: HTMLElement): void;
  t: Translate;
}) {
  const more = useRef<HTMLButtonElement>(null);
  return (
    <Dropdown>
      {() => (
        <>
          <ButtonGroup aria-label={t("mcp.add")} variant="primary">
            <Button onClick={(event) => onAdd(event.currentTarget)}>
              <Icon glyph={Plus} size="sm" /> {t("mcp.add")}
            </Button>
            <Button
              ref={more}
              render={<Dropdown.Trigger />}
              aria-label={t("mcp.add.more")}
              isIconOnly
            >
              <ButtonGroup.Separator />
              <Icon glyph={ChevronDown} size="xs" />
            </Button>
          </ButtonGroup>
          <Dropdown.Popover
            placement="bottom end"
            aria-label={t("mcp.add.more")}
          >
            <Dropdown.Menu>
              <Dropdown.Item onAfterClose={() => onImport(more.current!)}>
                {t("mcp.import")}
              </Dropdown.Item>
            </Dropdown.Menu>
          </Dropdown.Popover>
        </>
      )}
    </Dropdown>
  );
}

function McpServersPane({
  context,
  locale,
  settings,
}: {
  context: WorkbenchContext;
  locale: string;
  settings: MCPSettings;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const t = useTranslator(CATALOGS, locale);
  const [attempt, setAttempt] = useState(0);
  const observe = useEffectEvent(() => settings.observe(context));
  useEffect(() => observe(), [settings, context.signal, attempt]);
  const [task, setTask] = useState<Task>();
  const [said, setSaid] = useState<string>();
  const [search, setSearch] = useState("");
  const field = useRef<HTMLInputElement>(null);
  const { openedFrom, finalFocus } = useFocusReturn();

  const servers = state.servers.data;
  const query = search.trim().toLowerCase();
  const shown = servers?.filter((server) => describes(server, query));
  const groups = (["user", "installation"] as const)
    .map((origin) => ({
      origin,
      servers: shown?.filter((server) => server.origin === origin) ?? [],
    }))
    .filter((group) => group.servers.length);
  const latest =
    task &&
    "server" in task &&
    (servers?.find(({ id }) => id === task.server.id) ?? task.server);

  const open = (next: Task) => (opener: HTMLElement) => {
    openedFrom(opener);
    setSaid(undefined);
    setTask(next);
  };
  const close = () => setTask(undefined);
  const finish = (outcome: string) => {
    close();
    setSaid(outcome);
  };
  const dialog = { context, settings, finalFocus, t, onClose: close };

  return (
    <PinnedList
      controls={
        <FilterBar
          label={t("title")}
          search={
            <SearchField
              ref={field}
              aria-label={t("mcp.search")}
              placeholder={t("mcp.search")}
              clearLabel={t("common.clearSearch")}
              value={search}
              onValueChange={setSearch}
            />
          }
          actions={
            <AddServer
              onAdd={open({ kind: "add" })}
              onImport={(opener) => {
                settings.beginImport(context);
                open({ kind: "import" })(opener);
              }}
              t={t}
            />
          }
        />
      }
    >
      <p role="status" {...stylex.props(vocab.spoken)}>
        {said}
      </p>
      {!servers && state.servers.phase === "loading" && (
        <SkeletonList label={t("common.loading")} />
      )}
      <ReadFailure
        read={
          state.observationFailure && state.servers.phase !== "failed"
            ? { phase: "failed", data: servers, ...state.observationFailure }
            : state.servers
        }
        title={servers ? undefined : t("mcp.error.load")}
        t={t}
        retry={() => setAttempt((count) => count + 1)}
      />
      {[editorKey(), IMPORT].map(
        (resource) =>
          resource !== taskKey(task) &&
          state.commands.get(resource)?.phase === "unknown" && (
            <CommandFeedback
              key={resource}
              context={context}
              settings={settings}
              resource={resource}
              t={t}
            />
          ),
      )}
      {servers && !groups.length && (
        <EmptyState
          icon={Server}
          size="compact"
          title={t(servers.length ? "mcp.search.none" : "mcp.empty")}
          action={
            servers.length > 0 && (
              <Button
                variant="tertiary"
                size="sm"
                onClick={() => {
                  setSearch("");
                  field.current?.focus();
                }}
              >
                {t("common.clearSearch")}
              </Button>
            )
          }
        />
      )}
      {groups.map((group) => (
        <PanelSection
          key={group.origin}
          title={
            servers?.some(({ origin }) => origin !== servers[0]!.origin) &&
            t(`mcp.group.${group.origin}`)
          }
        >
          <RecordGroup variant="list">
            {group.servers.map((server) => (
              <ServerRow
                key={server.id}
                context={context}
                settings={settings}
                server={server}
                isOpen={taskKey(task) === editorKey(server.id)}
                open={(kind, opener) => open({ kind, server })(opener)}
                t={t}
              />
            ))}
          </RecordGroup>
        </PanelSection>
      ))}
      <DialogPresence>
        {task?.kind === "add" && (
          <ServerDialog
            {...dialog}
            onDone={() => finish(t("mcp.said.added"))}
          />
        )}
        {task?.kind === "import" && (
          <ImportDialog
            {...dialog}
            onDone={(count) => finish(t("mcp.import.ok", { count }))}
          />
        )}
        {task?.kind === "edit" && latest && (
          <ServerDialog
            {...dialog}
            server={latest}
            onDone={() => finish(t("mcp.said.saved"))}
          />
        )}
        {task?.kind === "delete" && latest && (
          <ConfirmDialog
            open
            title={t("mcp.delete.title", { server: latest.name })}
            description={t("mcp.delete.body")}
            confirmLabel={t("common.delete")}
            cancelLabel={t("common.cancel")}
            destructive
            isPending={state.commands.get(latest.id)?.phase === "running"}
            disabled={settings.busy(latest.id)}
            finalFocus={finalFocus}
            onConfirm={async () => {
              if (await settings.remove(context, directoryTarget(latest)))
                finish(t("mcp.said.deleted"));
            }}
            onCancel={close}
          >
            <CommandFeedback
              context={context}
              settings={settings}
              resource={latest.id}
              t={t}
              onSettled={() => finish(t("mcp.said.deleted"))}
            />
          </ConfirmDialog>
        )}
      </DialogPresence>
    </PinnedList>
  );
}
