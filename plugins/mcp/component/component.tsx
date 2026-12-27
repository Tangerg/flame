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
import { Plus, Server } from "@flame/icons/react";
import {
  Announcement,
  Button,
  ConfirmDialog,
  DialogPresence,
  Dropdown,
  EmptyState,
  FilterBar,
  Icon,
  PinnedList,
  RecordGroup,
  SearchField,
  useFocusReturn,
  SkeletonList,
  SplitButton,
} from "@flame/ui";
import { CommandFeedback, ReadFailure } from "./feedback";
import { ImportDialog } from "./importDialog";
import { directoryTarget, serverAddress } from "./model";
import { ServerDialog } from "./serverDialog";
import { ServerRow, type ServerTask } from "./serverRow";
import { ADD, IMPORT, MCPSettings, serverKey } from "./settings";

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
  | { kind: typeof ADD | typeof IMPORT }
  | { kind: ServerTask; server: MCPServer };

/** The commands that its dialog tells about. */
const taskKey = (task: Task) =>
  "server" in task ? serverKey(task.server.name) : task.kind;

const describes = (server: MCPServer, query: string) =>
  [server.name, server.description, serverAddress(server)]
    .join("\n")
    .toLowerCase()
    .includes(query);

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
    <SplitButton
      onClick={(event) => onAdd(event.currentTarget)}
      menuLabel={t("mcp.add.more")}
      menuRef={more}
      menu={
        <Dropdown.Item onAfterClose={() => onImport(more.current!)}>
          {t("mcp.import")}
        </Dropdown.Item>
      }
    >
      <Icon glyph={Plus} size="sm" /> {t("mcp.add")}
    </SplitButton>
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
  const concerned = task && taskKey(task);
  const latest =
    task &&
    "server" in task &&
    (servers?.find(({ name }) => name === task.server.name) ?? task.server);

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
  const dialog = { context, settings, locale, finalFocus, t, onClose: close };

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
              onAdd={open({ kind: ADD })}
              onImport={(opener) => {
                settings.beginImport(context);
                open({ kind: IMPORT })(opener);
              }}
              t={t}
            />
          }
        />
      }
    >
      <Announcement>{said}</Announcement>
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
      {[ADD, IMPORT].map(
        (resource) =>
          resource !== concerned &&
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
      {shown?.length === 0 && (
        <EmptyState
          icon={Server}
          size="compact"
          title={t(servers?.length ? "mcp.search.none" : "mcp.empty")}
          action={
            Boolean(servers?.length) && (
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
      {shown && shown.length > 0 && (
        <RecordGroup variant="list">
          {shown.map((server) => (
            <ServerRow
              key={server.name}
              context={context}
              settings={settings}
              server={server}
              isOpen={concerned === serverKey(server.name)}
              open={(kind, opener) => open({ kind, server })(opener)}
              t={t}
            />
          ))}
        </RecordGroup>
      )}
      <DialogPresence>
        {task?.kind === ADD && (
          <ServerDialog
            {...dialog}
            onDone={() => finish(t("mcp.said.added"))}
          />
        )}
        {task?.kind === IMPORT && (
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
        {task?.kind === "delete" && concerned && latest && (
          <ConfirmDialog
            open
            title={t("mcp.delete.title", { server: latest.name })}
            description={t("mcp.delete.body")}
            confirmLabel={t("common.delete")}
            cancelLabel={t("common.cancel")}
            destructive
            isPending={state.commands.get(concerned)?.phase === "running"}
            disabled={settings.busy(concerned)}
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
              resource={concerned}
              t={t}
              onSettled={() => finish(t("mcp.said.deleted"))}
            />
          </ConfirmDialog>
        )}
      </DialogPresence>
    </PinnedList>
  );
}
