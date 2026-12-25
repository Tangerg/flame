import { useLayoutEffect, useRef, useState } from "react";
import {
  contributionTopic,
  SnapshotStatus,
  useKeptState,
  useRuntimeSnapshot,
  useTranslator,
  type PluginComponentProps,
  type Translate,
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
  SearchField,
  SplitButton,
} from "@flame/ui";
import { CommandNotice } from "./commandNotice";
import { FindSession } from "./findSession";
import { METHODS } from "./methods";
import { useOperations } from "./operations";
import { OriginFields, type Origin } from "./originFields";
import { refusalCode, refusalText } from "./refusals";
import { SessionList } from "./sessionList";
import { SessionPage } from "./sessionPage";
import {
  agentNames,
  FIND,
  NEW,
  parseMessages,
  placeOf,
  sessionName,
} from "./sessions";
import { useCommand } from "./useCommand";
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

function StartButton({
  onNew,
  onFind,
  t,
}: {
  onNew(opener: HTMLElement): void;
  onFind(opener: HTMLElement): void;
  t: Translate;
}) {
  const more = useRef<HTMLButtonElement>(null);
  return (
    <SplitButton
      onClick={(event) => onNew(event.currentTarget)}
      menuLabel={t("new.more")}
      menuRef={more}
      menu={
        <Dropdown.Item onAfterClose={() => onFind(more.current!)}>
          {t("find")}
        </Dropdown.Item>
      }
    >
      <Icon glyph={Plus} size="sm" /> {t("new")}
    </SplitButton>
  );
}

export function ACPSessions({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const operations = useOperations(context);
  const { views } = context;
  const here = context.workspace?.hostPath;

  const [place, setPlace] = useState<string>();
  // Known before the first paint, so a link does not pass through the list.
  useLayoutEffect(
    () => views?.subscribeTarget((target) => setPlace(placeOf(target))),
    [views],
  );
  // Belongs to the place it names, which a link may replace.
  const [visit, setVisit] = useState<{
    of: string;
    page: string;
    row?: HTMLElement;
  }>();
  const { page, row } =
    visit && visit.of === place ? visit : { page: place, row: undefined };
  const shownPlace = useRef(place);
  useLayoutEffect(() => {
    shownPlace.current = place;
  }, [place]);

  function go(next?: string, from?: { row?: HTMLElement; page?: string }) {
    setVisit(
      next === undefined ? undefined : { of: next, page: next, ...from },
    );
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
    place ? "behind" : "in view",
  );
  const sessions = listed.value?.sessions;
  const agents = catalog.value?.agents ?? [];
  const isAgentShown = agents.length > 1;
  const nameOf = agentNames(catalog.value);
  const agentOf = (origin: Parameters<typeof nameOf>[0]) =>
    nameOf(origin) || t("agent");

  const [chosen, setChosen] = useState<Origin>();
  const origin = {
    cwd: here ?? "",
    ...chosen,
    agentId: chosen?.agentId ?? catalog.value?.defaultAgentId,
  };
  const [messages, setMessages] = useKeptState(
    context,
    "messages",
    parseMessages,
  );
  const write = (of: string, text: string) =>
    setMessages(({ [of]: _, ...others } = {}) =>
      text ? { ...others, [of]: text } : others,
    );
  const [isFolderMissing, setFolderMissing] = useState(false);
  const create = useCommand(context, operations, METHODS.create, "create");
  const isFolderRefused = refusalCode(create.error) === "workspace_unavailable";
  const folder = useRef<HTMLInputElement>(null);
  const message = useRef<HTMLTextAreaElement>(null);
  useLayoutEffect(() => {
    if (isFolderRefused && message.current)
      handoffFocus(message.current, folder.current);
  }, [isFolderRefused]);

  function start() {
    if (!origin.cwd.trim()) {
      setFolderMissing(true);
      folder.current?.focus();
      return;
    }
    void create.send(
      {
        agentId: origin.agentId,
        cwd: origin.cwd.trim(),
        text: messages?.[NEW] ?? "",
      },
      ({ id }) => {
        write(NEW, "");
        if (shownPlace.current === NEW) go(id, { page: NEW });
      },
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
  const agent = agentOf(opened ?? origin);

  const startButton = (
    <StartButton
      onNew={(row) => go(NEW, { row })}
      onFind={(row) => go(FIND, { row })}
      t={t}
    />
  );
  const createNotice = (
    <CommandNotice commands={[create]} agent={agent} t={t} />
  );

  return (
    <RecordPanel
      label={t("title")}
      header={<PanelHeader title={t("title")} />}
      edgeToEdge={place !== undefined && place !== FIND}
      controls={
        sessions &&
        sessions.length > 0 && (
          <FilterBar
            label={t("title")}
            search={
              <SearchField
                ref={field}
                aria-label={t("search")}
                placeholder={t("search")}
                clearLabel={t("common.clearSearch")}
                value={search}
                onValueChange={setSearch}
              />
            }
            actions={startButton}
          />
        )
      }
      feedback={
        place ? (
          talk.value && (
            <SnapshotStatus
              snapshot={talk}
              failed={t("talk.failed")}
              explain={(error, t) => refusalText(error, t, agent)}
              t={t}
            />
          )
        ) : (
          <>
            <SnapshotStatus snapshot={listed} failed={t("list.failed")} t={t} />
            {createNotice}
          </>
        )
      }
      opened={
        place && page
          ? {
              id: page,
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
              initialFocus: place === FIND ? undefined : message,
              children:
                place === FIND ? (
                  <FindSession
                    context={context}
                    operations={operations}
                    agents={agents}
                    agentOf={agentOf}
                    origin={origin}
                    onOrigin={setChosen}
                    onOpen={(id) => go(id)}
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
                          onChange={(next) => {
                            setChosen(next);
                            setFolderMissing(false);
                            create.leave();
                          }}
                          folder={folder}
                          error={
                            isFolderMissing
                              ? t("folder.required")
                              : isFolderRefused
                                ? t("refused.folder")
                                : undefined
                          }
                          disabled={create.running}
                          t={t}
                        />
                      ),
                      notice: !isFolderRefused && createNotice,
                      isRunning: create.running,
                      isHeld: create.busy,
                      onStart: start,
                    }}
                    reading={talk}
                    agent={agent}
                    isAgentShown={isAgentShown}
                    text={messages?.[place] ?? ""}
                    onText={(text) => write(place, text)}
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
          here={here}
          agentOf={(session) => (isAgentShown ? agentOf(session) : undefined)}
          onOpen={({ id }, row) => go(id, { row })}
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
