import { useRef } from "react";
import {
  failureText,
  PageControls,
  SnapshotStatus,
  type Translate,
  useRuntimeSnapshot,
} from "@flame/component-sdk";
import { Message } from "@flame/icons/react";
import {
  EmptyState,
  formatMoment,
  Notice,
  RecordMeta,
  RecordSummary,
  SearchOverlay,
} from "@flame/ui";
import type { WorktreeContext } from "./worktrees";

export interface SessionSearch {
  query: string;
  cursors: string[];
  unopened?: { title: string; reason: string };
}

export function SessionPicker({
  t,
  locale,
  context,
  workspaceId,
  search,
  onChange,
}: {
  t: Translate;
  locale: string;
  context: WorktreeContext;
  workspaceId: string;
  search?: SessionSearch;
  onChange(value?: SessionSearch): void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const { query, cursors } = search ?? { query: "", cursors: [] };
  const term = query.trim();
  const cursor = cursors.at(-1);
  const subject = JSON.stringify([workspaceId, term, cursor]);
  const read = useRuntimeSnapshot(
    context,
    [],
    async (signal) => ({
      subject,
      page: await context.runtime.sessions.list(
        {
          workspaceId,
          search: term || undefined,
          cursor,
          limit: 20,
        },
        signal,
      ),
    }),
    subject,
  );
  const page = read.value?.subject === subject ? read.value.page : undefined;
  const status = (
    <SnapshotStatus
      snapshot={{ ...read, value: page }}
      failed={t("sessionUnread")}
      t={t}
    />
  );
  const open = async (id: string, title: string) => {
    const refuse = (reason: string) => {
      if (!context.signal.aborted && search)
        onChange({ ...search, unopened: { title, reason } });
    };
    try {
      if ((await context.openTaskSession?.(workspaceId, id)) === "missing")
        refuse(t("common.sessionMissing"));
    } catch (error) {
      refuse(failureText(error, t));
    }
  };
  return (
    <SearchOverlay
      open={!!search}
      onOpenChange={(next) => {
        if (!next) onChange();
      }}
      label={t("choose")}
      placeholder={t("searchSessions")}
      query={{
        value: query,
        ref: input,
        onChange: (value) => onChange({ query: value, cursors: [] }),
      }}
      notice={
        <>
          {search?.unopened && (
            <Notice status="danger" title={search.unopened.title}>
              {search.unopened.reason}
            </Notice>
          )}
          {page && status}
        </>
      }
      empty={
        !search?.unopened && (
          <EmptyState size="compact" icon={Message} title={t("emptySearch")} />
        )
      }
      feedback={page ? undefined : status}
      options={() =>
        (page?.items ?? []).map(({ session, preferences }) => {
          const title = session.title || t("common.untitledSession");
          const time = session.lastActivityAt;
          return {
            key: session.id,
            onSelect: () => void open(session.id, title),
            children: (
              <RecordSummary
                title={title}
                status={
                  preferences.favorite && <RecordMeta>{t("pinned")}</RecordMeta>
                }
                time={
                  <time dateTime={time}>
                    {formatMoment(locale, time, "second")}
                  </time>
                }
              />
            ),
          };
        })
      }
      footer={
        (cursors.length > 0 || !!page?.next) && (
          <PageControls
            label={t("choose")}
            previous={cursors.length > 0}
            next={!!page?.next}
            start={{ page: cursors.length, first: input }}
            onMove={(to) => {
              if (to === "previous")
                onChange({ query, cursors: cursors.slice(0, -1) });
              else if (page?.next)
                onChange({ query, cursors: [...cursors, page.next] });
            }}
            t={t}
          />
        )
      }
    />
  );
}
