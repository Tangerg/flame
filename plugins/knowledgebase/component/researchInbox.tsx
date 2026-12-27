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
import {
  checkProjects,
  readInboxBackground,
  type ProjectChecks,
} from "./projectChecks";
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

interface Props {
  context: WorkbenchContext;
  locale: string;
  t: Translate;
}

export function ResearchInbox(props: Props) {
  const { context, t } = props;
  const projects = useRuntimeSnapshot(
    context,
    [{ name: "projects" }],
    (signal) =>
      context.runtime.projects
        .list({ archived: false }, signal)
        .autoPagingToArray(),
  );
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
  notices: ReturnType<typeof researchNotices>;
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
        return { notices: researchNotices(id, lists, t), unread: lists.unread };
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
            {notices.map(({ target, title, status }) => (
              <RecordButton
                key={target}
                ref={bequeathFocus}
                disabled={!context.views}
                onClick={({ currentTarget }) =>
                  context.views?.open(RESEARCH_VIEW, target, currentTarget)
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
