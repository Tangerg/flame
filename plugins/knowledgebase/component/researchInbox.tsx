import { useRef } from "react";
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
  PageLinks,
  PanelSection,
  RecordButton,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import { addressText, recordKey, RESEARCH_VIEW, type Opened } from "./address";
import { useOperations } from "./operations";
import { missingPageLabels } from "./passages";
import {
  checkProjects,
  readInboxBackground,
  type ProjectChecks,
} from "./projectChecks";
import { refusalText } from "./refusals";
import { readLists, type Lists } from "./useLists";

interface ReviewItem {
  opened: Opened;
  title: string;
  status: string;
  pages?: readonly number[];
}

function researchNotices({ claims, materials, works }: Lists, t: Translate) {
  const notices: ReviewItem[] = [];
  for (const { id, statement, state } of claims) {
    if (state === "current") continue;
    notices.push({
      opened: { part: "claims", id },
      title: statement ?? t("claim.withheld"),
      status: t(`claim.${state}`),
    });
  }
  for (const { id, displayTitle: title, missingPdfPages: pages } of materials) {
    if (!pages?.length) continue;
    const page = pages[0]!;
    notices.push({
      opened: { part: "materials", id, page },
      title,
      pages,
      status:
        pages.length === 1
          ? t("inboxGap", { page })
          : t("material.gaps", { count: pages.length }),
    });
  }
  for (const { id, title, state } of works) {
    if (state !== "recheck") continue;
    notices.push({
      opened: { part: "works", id },
      title: title || t("work.withheld"),
      status: title ? t("inboxWorkRecheck") : t("work.withheld.why"),
    });
  }
  return notices;
}

interface Props {
  context: WorkbenchContext;
  locale: string;
  t: Translate;
}

function ReviewRow({
  item: { opened, title, status, pages },
  projectId,
  context: { views },
  locale,
  t,
}: Props & { item: ReviewItem; projectId: string }) {
  const row = useRef<HTMLButtonElement>(null);
  const open = (target: Opened, opener: HTMLElement) =>
    views?.open(
      RESEARCH_VIEW,
      addressText({ projectId, opened: target }),
      opener,
    );
  return (
    <RecordButton
      ref={pages ? row : bequeathFocus}
      disabled={!views}
      onClick={({ currentTarget }) => open(opened, currentTarget)}
      actions={
        pages &&
        pages.length > 1 && (
          <PageLinks
            {...missingPageLabels(title, t)}
            pages={pages}
            locale={locale}
            disabled={!views}
            onPageChange={(page, opener) =>
              open(
                { part: "materials", id: opened.id, page },
                row.current ?? opener,
              )
            }
          />
        )
      }
    >
      <RecordSummary
        title={<RecordExcerpt>{title}</RecordExcerpt>}
        description={status}
      />
    </RecordButton>
  );
}

export function useInboxProjects(context: WorkbenchContext) {
  return useRuntimeSnapshot(context, [{ name: "projects" }], (signal) =>
    context.runtime.projects
      .list({ archived: false }, signal)
      .autoPagingToArray(),
  );
}

export function ResearchInbox({
  projects,
  ...props
}: Props & { projects: ReturnType<typeof useInboxProjects> }) {
  const { t } = props;
  const title = t("inboxProjects");
  return (
    <PanelSection title={title} aria-label={title} tabIndex={-1}>
      <SnapshotStatus
        snapshot={projects}
        failed={t("inboxCheckIncomplete")}
        t={t}
      />
      {projects.value &&
        (projects.value.length ? (
          <ProjectReviews {...props} projects={projects.value} />
        ) : (
          <Metadata>{t("inboxNoProjects")}</Metadata>
        ))}
    </PanelSection>
  );
}

interface Review {
  notices: ReviewItem[];
  unread: unknown[];
}

function ProjectReviews({
  projects,
  context,
  locale,
  t,
}: Props & { projects: readonly { id: string; name: string }[] }) {
  const operations = useOperations(context);
  const scope = JSON.stringify(projects.map(({ id }) => id));
  const research = useRuntimeSnapshot<ProjectChecks<Review>>(
    context,
    [contributionTopic(context)],
    (signal, previous) =>
      checkProjects(projects, signal, previous, async (id) => {
        const lists = await readLists(operations, id, locale, signal);
        return { notices: researchNotices(lists, t), unread: lists.unread };
      }),
    locale + scope,
  );
  const background = useRuntimeSnapshot<ProjectChecks<boolean>>(
    context,
    [{ name: "background" }],
    (signal, previous) =>
      readInboxBackground(context.runtime, projects, signal, previous),
    scope,
  );
  const reviews = research.value;
  const policies = background.value;
  const reviewErrors: unknown[] = [];
  const backgroundErrors: unknown[] = [];
  const rows = projects.map(({ id, name }) => {
    const review = reviews?.values.get(id);
    const paused = policies?.values.get(id);
    const problems: string[] = [];
    if (reviews?.failures.has(id)) {
      problems.push(t("lists.failed"));
      reviewErrors.push(reviews.failures.get(id));
    } else if (review?.unread.length) {
      problems.push(t("works.unread", { count: review.unread.length }));
      reviewErrors.push(...review.unread);
    }
    if (policies?.failures.has(id)) {
      problems.push(t("inboxBackgroundUnread"));
      backgroundErrors.push(policies.failures.get(id));
    }
    const notices = review?.notices ?? [];
    const count = notices.reduce(
      (sum, { pages }) => sum + (pages?.length ?? 1),
      0,
    );
    const summary = (
      <RecordSummary
        title={<bdi>{name}</bdi>}
        status={
          <RecordMeta>
            {notices.length > 0 && (
              <RecordMeta tone="warning">
                {t("inboxReview", { count })}
              </RecordMeta>
            )}
            {paused && (
              <RecordMeta tone="warning">{t("inboxPaused")}</RecordMeta>
            )}
            {review &&
              !notices.length &&
              !problems.length &&
              paused === false &&
              t("inboxClear")}
          </RecordMeta>
        }
        description={
          problems.length ? (
            <RecordMeta tone="warning">
              {problems.map((problem) => (
                <span key={problem}>{problem}</span>
              ))}
            </RecordMeta>
          ) : undefined
        }
      />
    );
    if (!notices.length)
      return (
        <RecordButton
          key={id}
          ref={bequeathFocus}
          disabled={!context.views}
          onClick={({ currentTarget }) =>
            context.views?.open(RESEARCH_VIEW, id, currentTarget)
          }
        >
          {summary}
        </RecordButton>
      );
    return (
      <ListRow key={id}>
        <Disclosure summary={summary}>
          <RecordGroup variant="list">
            {notices.map((item) => (
              <ReviewRow
                key={recordKey(item.opened.part, item.opened.id)}
                item={item}
                projectId={id}
                context={context}
                locale={locale}
                t={t}
              />
            ))}
          </RecordGroup>
        </Disclosure>
      </ListRow>
    );
  });
  const failures = new Set(
    [...reviewErrors, ...backgroundErrors].map((error) =>
      refusalText(error, t),
    ),
  );
  return (
    <>
      <SnapshotStatus
        snapshot={research}
        failed={t("lists.failed")}
        explain={refusalText}
        t={t}
      />
      {background.error !== undefined && (
        <SnapshotStatus
          snapshot={background}
          failed={t("inboxBackgroundUnread")}
          t={t}
        />
      )}
      {failures.size > 0 && (
        <Notice
          status="warning"
          title={t(
            reviews?.stale || policies?.stale
              ? "common.outOfDate"
              : "inboxCheckIncomplete",
          )}
          action={{
            label: t("common.retry"),
            onClick: () => {
              if (reviewErrors.length) research.reload();
              if (backgroundErrors.length) background.reload();
            },
            isPending: research.loading || background.loading,
          }}
        >
          {[...failures].join(" ")}
        </Notice>
      )}
      {reviews && <RecordGroup variant="list">{rows}</RecordGroup>}
    </>
  );
}
