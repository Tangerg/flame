import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import {
  pageLabels,
  failureText,
  type PluginComponentProps,
  SnapshotStatus,
  useRuntimeSnapshot,
  useTranslator,
} from "@flame/component-sdk";
import { Message } from "@flame/icons/react";
import {
  resultPage,
  ResultPager,
  ContentVisibility,
  EmptyState,
  SessionResult,
  Notice,
  SearchOverlay,
} from "@flame/ui";
import { sessionSearchCatalog } from "./catalog";
import { en } from "./locales/en";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { en, de, es, fr, ja, ko, zh, "zh-TW": zhTW };
const PAGE_SIZE = 20;

interface Search {
  query: string;
  page: number;
  unopened?: { title: string; reason: string; missing?: string };
}

const initial: Search = { query: "", page: 0 };

export function SessionSearch({ context, locale }: PluginComponentProps) {
  const { registerCommand } = context;
  const t = useTranslator(catalogs, locale);
  const [search, setSearch] = useState<Search>();

  useEffect(
    () =>
      registerCommand({
        id: "find",
        label: t("command"),
        run: () => setSearch((current) => (current ? undefined : initial)),
      }),
    [registerCommand, t],
  );

  return (
    <ContentVisibility visible={search !== undefined}>
      <Sessions
        context={context}
        locale={locale}
        search={search}
        onSearch={setSearch}
      />
    </ContentVisibility>
  );
}

function Sessions({
  context,
  locale,
  search,
  onSearch,
}: Pick<PluginComponentProps, "context" | "locale"> & {
  search: Search | undefined;
  onSearch: Dispatch<SetStateAction<Search | undefined>>;
}) {
  const { runtime, signal, openSession, captureFocusReturn } = context;
  const t = useTranslator(catalogs, locale);
  const input = useRef<HTMLInputElement>(null);
  const read = useRuntimeSnapshot(
    context,
    [{ name: "sessions" }],
    async (reading) => {
      const [cards, workspaces] = await Promise.all([
        runtime.sessions.list(undefined, reading).autoPagingToArray(),
        runtime.workspaces.list(undefined, reading).autoPagingToArray(),
      ]);
      return { cards, workspaces };
    },
  );
  const { query, page: requested, unopened } = search ?? initial;
  const missing = unopened?.missing;
  const sessions = useMemo(
    () =>
      read.value &&
      sessionSearchCatalog(
        missing
          ? read.value.cards.filter(({ session }) => session.id !== missing)
          : read.value.cards,
        read.value.workspaces,
        t("common.untitledSession"),
        (id) => t("worktree", { id }),
      ),
    [read.value, missing, t],
  );
  const { items, page, controls } = resultPage({
    items: (limit) => sessions?.matches(query, limit) ?? [],
    page: requested,
    size: PAGE_SIZE,
    locale,
    onPageChange: (page) => onSearch({ query, page }),
  });
  const status = <SnapshotStatus snapshot={read} failed={t("failed")} t={t} />;
  const open = (id: string, title: string) => {
    const refuse = (reason: string, missing?: string) => {
      if (!signal.aborted) {
        onSearch(
          (current) =>
            current ?? { query, page, unopened: { title, reason, missing } },
        );
      }
    };
    void openSession?.(id).then(
      (outcome) => {
        if (outcome === "missing") refuse(t("common.sessionMissing"), id);
      },
      (error: unknown) => refuse(failureText(error, t)),
    );
  };

  return (
    <SearchOverlay
      open={search !== undefined}
      onOpenChange={(next) => onSearch(next ? initial : undefined)}
      query={{
        value: query,
        ref: input,
        onChange: (value) => onSearch({ query: value, page: 0 }),
      }}
      captureFocusReturn={captureFocusReturn}
      label={t("label")}
      placeholder={t("placeholder")}
      empty={
        !unopened && (
          <EmptyState icon={Message} size="compact" title={t("empty")} />
        )
      }
      notice={
        <>
          {unopened && (
            <Notice
              status="danger"
              title={t("unopened", { title: unopened.title })}
            >
              {unopened.reason}
            </Notice>
          )}
          {sessions && status}
        </>
      }
      feedback={sessions ? undefined : status}
      options={() =>
        items.map(({ id, title, path, time, workspace, repeatedTitle }) => ({
          id,
          onSelect: () => open(id, title),
          children: (
            <SessionResult
              title={title}
              path={path}
              workspace={workspace}
              time={time}
              locale={locale}
              precise={repeatedTitle}
            />
          ),
        }))
      }
      footer={
        (controls.previous || controls.next) && (
          <ResultPager
            label={t("label")}
            labels={pageLabels(t)}
            start={{ page, first: input }}
            {...controls}
          />
        )
      }
    />
  );
}
