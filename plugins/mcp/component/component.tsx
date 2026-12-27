import {
  useEffect,
  useEffectEvent,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  defineComponent,
  confirmationIssue,
  isVersionConflict,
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
import { ADD, IMPORT, MCPSettings, serverKey, serverName } from "./settings";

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
    task && "server" in task
      ? servers?.find(({ name }) => name === task.server.name)
      : undefined;
  const response = concerned ? state.feedback.get(concerned) : undefined;

  const open = (next: Task) => (opener: HTMLElement) => {
    openedFrom(opener);
    if (next.kind === "delete") settings.dismissFeedback(taskKey(next));
    setSaid(undefined);
    setTask(next);
  };
  const close = () => {
    if (task?.kind === "delete") settings.dismissFeedback(taskKey(task));
    setTask(undefined);
  };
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
      feedback={[
        ...new Set([...state.commands.keys(), ...state.feedback.keys()]),
      ].map((resource) => {
        if (resource === concerned) return null;
        if (
          state.commands.get(resource)?.phase !== "unknown" &&
          state.feedback.get(resource)?.kind !== "error"
        )
          return null;
        const name = serverName(resource);
        if (shown?.some((server) => server.name === name)) return null;
        return (
          <CommandFeedback
            key={resource}
            context={context}
            settings={settings}
            resource={resource}
            title={name ?? t(resource === ADD ? "mcp.add" : "mcp.import")}
            onDismiss={() => settings.dismissFeedback(resource)}
            finalFocus={field}
            t={t}
          />
        );
      })}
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
        {task?.kind === "edit" && (
          <ServerDialog
            {...dialog}
            server={latest ?? task.server}
            onDone={() => finish(t("mcp.said.saved"))}
          />
        )}
        {task?.kind === "delete" && concerned && (
          <ConfirmDialog
            open
            title={t("mcp.delete.title", { server: task.server.name })}
            description={t("mcp.delete.body")}
            confirmLabel={t("common.delete")}
            cancelLabel={t("common.cancel")}
            destructive
            isPending={state.commands.get(concerned)?.phase === "running"}
            disabled={settings.busy(concerned)}
            invalidated={
              !settings.busy(concerned) &&
              confirmationIssue(
                t,
                task.server.version,
                latest?.version,
                response?.kind === "error" && isVersionConflict(response.error),
              )
            }
            finalFocus={finalFocus}
            onConfirm={async () => {
              if (await settings.remove(context, directoryTarget(task.server)))
                finish(t("mcp.said.deleted"));
            }}
            onCancel={close}
            feedback={
              <CommandFeedback
                context={context}
                settings={settings}
                resource={concerned}
                t={t}
                onSettled={() => finish(t("mcp.said.deleted"))}
              />
            }
          />
        )}
      </DialogPresence>
    </PinnedList>
  );
}
