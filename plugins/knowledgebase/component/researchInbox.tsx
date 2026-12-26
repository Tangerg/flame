import { Fragment } from "react";
import {
  contributionTopic,
  SnapshotStatus,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  bequeathFocus,
  Disclosure,
  ListRow,
  Metadata,
  Notice,
  PanelSection,
  RecordButton,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import { addressText, RESEARCH_VIEW } from "./address";
import { useOperations } from "./operations";
import { refusalText } from "./refusals";
import { readLists, type Lists } from "./useLists";

function researchNotices(
  projectId: string,
  { claims, materials, works }: Lists,
  t: Translate,
) {
  return [
    ...claims
      .filter(({ state }) => state !== "current")
      .map(({ id, statement, state }) => ({
        target: addressText({ projectId, opened: { part: "claims", id } }),
        title: statement ?? t("claim.withheld"),
        status: t(`claim.${state}`),
      })),
    ...materials.flatMap(({ id, title, missingPdfPages = [] }) =>
      missingPdfPages.map((page) => ({
        target: addressText({
          projectId,
          opened: { part: "materials", id, page },
        }),
        title,
        status: t("inboxGap", { page }),
      })),
    ),
    ...works
      .filter(({ state }) => state === "recheck")
      .map(({ id, title }) => ({
        target: addressText({ projectId, opened: { part: "works", id } }),
        title: title || t("work.withheld"),
        status: title ? t("inboxWorkRecheck") : t("work.withheld.why"),
      })),
  ];
}

export function ResearchInbox({
  context,
  locale,
  t,
}: {
  context: WorkbenchContext;
  locale: string;
  t: Translate;
}) {
  const operations = useOperations(context);
  const research = useRuntimeSnapshot(
    context,
    [{ name: "projects" }, contributionTopic(context)],
    async (signal) => {
      const projects = await context.runtime.projects
        .list({ archived: false }, signal)
        .autoPagingToArray();
      const rows = [];
      for (const { id, name } of projects) {
        try {
          const lists = await readLists(operations, id, locale, signal);
          rows.push({
            id,
            name,
            notices: researchNotices(id, lists, t),
            unread: lists.unread,
          });
        } catch (error) {
          signal.throwIfAborted();
          rows.push({ id, name, notices: [], unread: [error] });
        }
      }
      return rows;
    },
    locale,
  );
  const projects = research.value ?? [];
  const background = useRuntimeSnapshot(
    context,
    projects.length ? [{ name: "background" }] : [],
    async (signal) => {
      const paused = new Set<string>();
      for (const { id } of projects) {
        const { policy } = await context.runtime.projects.background(
          { projectId: id, limit: 1 },
          signal,
        );
        if (policy.paused) paused.add(id);
      }
      return paused;
    },
    JSON.stringify(projects.map(({ id }) => id)),
  );
  return (
    <PanelSection title={t("inboxProjects")}>
      <SnapshotStatus
        snapshot={research}
        failed={t("inboxCheckIncomplete")}
        explain={refusalText}
        t={t}
      />
      {background.error !== undefined && (
        <SnapshotStatus
          snapshot={background}
          failed={t("inboxCheckIncomplete")}
          t={t}
        />
      )}
      {research.value?.length === 0 && (
        <Metadata>{t("inboxNoProjects")}</Metadata>
      )}
      <RecordGroup variant="list" hidden={!projects.length}>
        {projects.map(({ id, name, notices, unread }) => {
          const paused = background.value?.has(id);
          const summary = (
            <RecordSummary
              title={<bdi>{name}</bdi>}
              status={
                <RecordMeta>
                  {notices.length > 0 && (
                    <RecordMeta tone="warning">
                      {t("inboxReview", { count: notices.length })}
                    </RecordMeta>
                  )}
                  {paused && (
                    <RecordMeta tone="warning">{t("inboxPaused")}</RecordMeta>
                  )}
                  {!notices.length &&
                    !unread.length &&
                    !paused &&
                    t("inboxClear")}
                </RecordMeta>
              }
            />
          );
          return (
            <Fragment key={id}>
              {notices.length ? (
                <ListRow>
                  <Disclosure summary={summary}>
                    <RecordGroup variant="list">
                      {notices.map(({ target, title, status }) => (
                        <RecordButton
                          key={target}
                          ref={bequeathFocus}
                          disabled={!context.views}
                          onClick={({ currentTarget }) =>
                            context.views?.open(
                              RESEARCH_VIEW,
                              target,
                              currentTarget,
                            )
                          }
                        >
                          <RecordSummary
                            title={<RecordExcerpt>{title}</RecordExcerpt>}
                            description={status}
                          />
                        </RecordButton>
                      ))}
                    </RecordGroup>
                  </Disclosure>
                </ListRow>
              ) : (
                <RecordButton
                  ref={bequeathFocus}
                  disabled={!context.views}
                  onClick={({ currentTarget }) =>
                    context.views?.open(RESEARCH_VIEW, id, currentTarget)
                  }
                >
                  {summary}
                </RecordButton>
              )}
              {unread.length > 0 && (
                <Notice
                  status="warning"
                  title={t("inboxCheckIncomplete")}
                  action={{
                    label: t("common.retry"),
                    onClick: research.reload,
                    isPending: research.loading,
                  }}
                >
                  {refusalText(unread[0], t)}
                </Notice>
              )}
            </Fragment>
          );
        })}
      </RecordGroup>
    </PanelSection>
  );
}
