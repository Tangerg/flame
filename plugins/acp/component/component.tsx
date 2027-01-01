import { useMemo, useLayoutEffect, useRef, useState } from "react";
import {
  CommandStatus,
  contributionTopic,
  folderLocator,
  KeptStateNotice,
  SnapshotStatus,
  useRuntimeSnapshot,
  useTranslator,
  type PluginComponentProps,
} from "@flame/component-sdk";
import { Message, Plus } from "@flame/icons/react";
import {
  Button,
  Dropdown,
  EmptyState,
  FilterBar,
  handoffFocus,
  Icon,
  PanelHeader,
  RecordPanel,
  SplitButton,
} from "@flame/ui";
import { FindSession } from "./findSession";
import { METHODS } from "./methods";
import { useOperations } from "./operations";
import { OriginFields, type Origin } from "./originFields";
import { refusalCode, refusalRemedy, refusalText } from "./refusals";
import { SessionList } from "./sessionList";
import { SessionPage } from "./sessionPage";
import { agentNames, FIND, NEW, placeOf, sessionName } from "./sessions";
import { useCommand } from "./useCommand";
import { useMessages } from "./useMessages";
import { useTalk } from "./useTalk";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export function ACPSessions({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const operations = useOperations(context);
  const { views } = context;
  const here = context.workspace;

  const [place, setPlace] = useState<string>();
  // Known before the first paint, so a link does not pass through the list.
  useLayoutEffect(
    () => views?.subscribeTarget((target) => setPlace(placeOf(target))),
    [views],
  );
  const startRef = useRef<HTMLButtonElement>(null);
  const more = useRef<HTMLButtonElement>(null);
  const [opener, setOpener] = useState<{ id: string; row: HTMLElement }>();
  const row =
    place === NEW
      ? startRef
      : place === FIND
        ? more
        : opener?.id === place
          ? opener?.row
          : undefined;
  const shownPlace = useRef(place);
  useLayoutEffect(() => {
    shownPlace.current = place;
  }, [place]);

  function go(next?: string, row?: HTMLElement) {
    setOpener(next && row ? { id: next, row } : undefined);
    setPlace(next);
    views?.replaceTarget?.(next ?? "");
  }

  const sessionId = place === NEW || place === FIND ? undefined : place;
  const talk = useTalk(context, operations, sessionId);
  const catalog = useRuntimeSnapshot(context, [], (signal) =>
    operations.query(METHODS.agents, {}, signal),
  );
  // Nobody reads the list behind an opened session, which changes all the time.
  const listed = useRuntimeSnapshot(
    context,
    place ? [] : [contributionTopic(context)],
    (signal) => operations.query(METHODS.registered, {}, signal),
    { refreshOn: place },
  );
  const sessions = listed.value?.sessions;
  const agents = catalog.value?.agents ?? [];
  const isAgentShown = agents.length > 1;
  const nameOf = agentNames(catalog.value);
  const agentOf = (origin: Parameters<typeof nameOf>[0]) =>
    nameOf(origin) || t("agent");

  const defaultAgent = catalog.value?.defaultAgentId;
  const defaults = useMemo<Origin>(
    () => ({
      folder: {
        hostPath: here?.hostPath ?? "",
        workspaceId: here?.workspaceId,
      },
      agentId: defaultAgent,
    }),
    [here, defaultAgent],
  );
  const [chosen, setChosen] = useState<Origin>();
  const [lookup, setLookup] = useState<Origin>();
  const messages = useMessages(context, operations);
  const first = messages.at(NEW);
  const origin: Origin = first.text
    ? (first.origin ?? { folder: { hostPath: "" } })
    : (chosen ?? defaults);
  const recipient = agents.find(({ id }) => id === origin.agentId);
  const canStart = catalog.error === undefined && recipient !== undefined;
  function editFirst(text: string) {
    if (!text) setChosen(origin);
    first.edit(text, origin);
  }
  function created({ id }: { id: string }, key?: string) {
    const stillWriting = shownPlace.current === NEW;
    first.confirmed(key, stillWriting ? id : undefined);
    setChosen(undefined);
    if (stillWriting) go(id);
  }
  const [isFolderMissing, setFolderMissing] = useState(false);
  const create = useCommand(
    context,
    operations,
    METHODS.create,
    "create",
    created,
  );
  const isFolderRefused = refusalCode(create.error) === "workspace_unavailable";
  const picker = useRef<HTMLButtonElement>(null);
  const folder = useRef<HTMLInputElement>(null);
  const message = useRef<HTMLTextAreaElement>(null);
  useLayoutEffect(() => {
    if (isFolderRefused && message.current) {
      handoffFocus(message.current, folder.current);
    }
  }, [isFolderRefused]);

  function start() {
    if (!canStart) return;
    if (!origin.folder.hostPath.trim()) {
      setFolderMissing(true);
      folder.current?.focus();
      return;
    }
    void create.send(
      {
        agentId: recipient.id,
        locator: folderLocator(origin.folder),
        text: first.text,
      },
      created,
      first.waiting,
    );
  }

  const [search, setSearch] = useState("");
  const query = search.trim().toLowerCase();
  const found = sessions?.filter((session) =>
    [sessionName(session, t), session.cwd, agentOf(session)]
      .join("\n")
      .toLowerCase()
      .includes(query),
  );
  const field = useRef<HTMLInputElement>(null);
  const opened =
    talk.value ?? sessions?.find((session) => session.id === sessionId);
  const agent =
    place === NEW ? (recipient?.name ?? "") : agentOf(opened ?? origin);

  function initialFocus() {
    if (place === FIND) return folder;
    if (place === NEW && !create.busy && first.text) {
      if (!recipient && agents.length) return picker;
      if (!origin.folder.hostPath.trim()) return folder;
    }
    return message;
  }

  function choose(next: Origin) {
    if (first.text) {
      first.edit(first.text, next);
    } else {
      setChosen(next);
    }
    setFolderMissing(false);
    create.leave();
    if (!recipient && agents.length === 1 && next.agentId === agents[0]!.id) {
      folder.current?.focus();
    }
  }

  const startButton = (
    <SplitButton
      ref={startRef}
      onClick={() => go(NEW)}
      menuLabel={t("new.more")}
      menuRef={more}
      menu={
        <Dropdown.Item onAfterClose={() => go(FIND)}>{t("find")}</Dropdown.Item>
      }
    >
      <Icon glyph={first.text ? Message : Plus} size="sm" />{" "}
      {t(first.text ? "new.draft" : "new")}
    </SplitButton>
  );
  const remedy = refusalRemedy(context, t);
  const createNotice = (
    <CommandStatus
      command={create}
      finalFocus={message}
      explain={(error, t) => refusalText(error, t, agent)}
      remedy={remedy}
      t={t}
    />
  );

  return (
    <RecordPanel
      label={t("title")}
      listPending={listed.loading || (!sessions && listed.error === undefined)}
      header={<PanelHeader title={t("title")} />}
      edgeToEdge={place !== undefined && place !== FIND}
      controls={
        sessions &&
        sessions.length > 0 && (
          <FilterBar
            label={t("title")}
            search={{
              ref: field,
              label: t("search"),
              clearLabel: t("common.clearSearch"),
              value: search,
              onValueChange: setSearch,
            }}
            actions={startButton}
          />
        )
      }
      feedback={
        <>
          <KeptStateNotice issues={[messages.issue]} t={t} />
          {place === FIND ? (
            <SnapshotStatus
              snapshot={catalog}
              failed={t("agents.failed")}
              t={t}
            />
          ) : place ? (
            talk.value && (
              <SnapshotStatus
                snapshot={talk}
                failed={t("talk.failed")}
                explain={(error, t) => refusalText(error, t, agent)}
                remedy={remedy}
                t={t}
              />
            )
          ) : (
            <>
              <SnapshotStatus
                snapshot={listed}
                failed={t("list.failed")}
                t={t}
              />
              {createNotice}
            </>
          )}
        </>
      }
      opened={
        place
          ? {
              id: place,
              row,
              title:
                place === FIND
                  ? t("find")
                  : place === NEW
                    ? t("common.untitledSession")
                    : opened
                      ? sessionName(opened, t)
                      : t("title"),
              backLabel: t("back"),
              onBack: () => go(),
              initialFocus: initialFocus(),
              children:
                place === FIND ? (
                  <FindSession
                    context={context}
                    operations={operations}
                    agents={agents}
                    agentOf={agentOf}
                    folder={folder}
                    asked={lookup ?? defaults}
                    onAsk={setLookup}
                    onOpen={(id) => {
                      if (shownPlace.current === FIND) go(id);
                    }}
                    locale={locale}
                    t={t}
                  />
                ) : (
                  <SessionPage
                    context={context}
                    operations={operations}
                    id={sessionId}
                    start={{
                      form: (
                        <OriginFields
                          context={context}
                          agents={agents}
                          value={origin}
                          picker={picker}
                          onChange={choose}
                          folder={folder}
                          error={
                            isFolderMissing
                              ? t("folder.required")
                              : isFolderRefused
                                ? t("refused.folder")
                                : undefined
                          }
                          disabled={create.busy}
                          t={t}
                        />
                      ),
                      notice: (
                        <>
                          <SnapshotStatus
                            snapshot={catalog}
                            failed={t("agents.failed")}
                            t={t}
                          />
                          {!isFolderRefused && createNotice}
                        </>
                      ),
                      isRunning: create.running,
                      isHeld: create.busy || !canStart,
                      onStart: start,
                    }}
                    reading={talk}
                    agent={agent}
                    isAgentShown={isAgentShown}
                    draft={
                      place === NEW
                        ? { ...first, edit: editFirst }
                        : messages.at(place)
                    }
                    field={message}
                    t={t}
                  />
                ),
            }
          : undefined
      }
    >
      {found && found.length > 0 && (
        <SessionList
          sessions={found}
          hasDraft={messages.has}
          here={here?.workspaceId}
          agentOf={(session) => (isAgentShown ? agentOf(session) : undefined)}
          onOpen={({ id }, row) => go(id, row)}
          locale={locale}
          t={t}
        />
      )}
      {sessions?.length === 0 && (
        <EmptyState
          icon={Message}
          title={t("empty")}
          sub={t("empty.hint")}
          action={startButton}
        />
      )}
      {sessions && sessions.length > 0 && found?.length === 0 && (
        <EmptyState
          icon={Message}
          size="compact"
          title={t("common.noMatches")}
          action={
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
          }
        />
      )}
    </RecordPanel>
  );
}
