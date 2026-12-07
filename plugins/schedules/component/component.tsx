import { useEffect, useState } from "react";
import {
  CommandActivity,
  defineComponent,
  type PluginComponentProps,
} from "@flame/component-sdk";
import {
  Panel,
  PanelHeader,
  PanelSection,
  RecordBody,
  RecordGroup,
  RecordMeta,
} from "@flame/ui";
import {
  useSchedules,
  useScheduleTranslation,
  enabled,
  type ScheduleState,
  UNFILTERED,
} from "./useSchedules";
import { ScheduleDeletion, ScheduleFeedback, ScheduleRow } from "./rows";
import {
  ScheduleCatalogEmpty,
  ScheduleControls,
  SchedulePager,
} from "./catalog";
import { ScheduleEditor } from "./editor";
import type { Command } from "./types";

function ScheduleReadStatus({
  read,
  liveError,
  t,
}: Pick<ScheduleState, "read" | "liveError" | "t">) {
  return (
    <>
      {read.loading && <p role="status">{t("reading")}</p>}
      {read.error && (
        <div role="alert">
          <p>{read.accepted ? t("read.errorRetained") : t("read.error")}</p>
          <RecordBody>{read.error}</RecordBody>
        </div>
      )}
      {liveError && (
        <div role="alert">
          <p>{t("live.error")}</p>
          <RecordBody>{liveError}</RecordBody>
        </div>
      )}
    </>
  );
}

// The page number appears only once the catalog spans more than one page.
function CatalogSummary({
  summary,
  page,
  rows,
  t,
}: Pick<ScheduleState, "summary" | "rows" | "t"> & {
  page: number | undefined;
}) {
  return (
    <span ref={summary} tabIndex={-1}>
      <RecordMeta>
        {page !== undefined && <span>{t("pages.current", { page })}</span>}
        <span>
          {t("catalog.enabled", { count: rows.filter(enabled).length })}
        </span>
        <span>
          {t("catalog.disabled", {
            count: rows.filter((item) => !enabled(item)).length,
          })}
        </span>
      </RecordMeta>
    </span>
  );
}

type SchedulePanelProps = PluginComponentProps & { observation: CommandActivity<Command> };

function defineScheduleCatalog(projectScoped: boolean) {
  return defineComponent((source) => {
    const observation = new CommandActivity<Command>(source.signal);
    return (props) =>
      projectScoped
        ? <ProjectCatalog {...props} observation={observation} />
        : <SchedulesPanel {...props} observation={observation} />;
  });
}

export const Schedules = defineScheduleCatalog(false);
export const ProjectSchedules = defineScheduleCatalog(true);

function ProjectCatalog(props: SchedulePanelProps) {
  const { context, locale } = props;
  const t = useScheduleTranslation(locale);
  const [projectId, setProjectId] = useState<string>();
  useEffect(() => context.views?.subscribeTarget(setProjectId), [context.views]);
  return projectId
    ? <SchedulesPanel key={projectId} {...props} projectId={projectId} />
    : <p role="status">{t("panel.chooseProject")}</p>;
}

function SchedulesPanel({
  context,
  locale,
  observation,
  projectId,
}: SchedulePanelProps & { projectId?: string }) {
  const schedules = useSchedules(context, locale, observation, projectId);
  const {
    t,
    notice,
    feedbackElement,
    command,
    pending,
    reconcile,
    searchElement,
    filterPage,
    editorOpen,
    read,
    busy,
    openPage,
    summary,
    liveError,
    edit,
    deleteTarget,
    page,
    rows,
    matching,
  } = schedules;
  const cursors = read.accepted?.cursors ?? [];
  const paginated = Boolean(cursors.length) || Boolean(page?.nextCursor);
  const title = t(projectId ? "panel.projectTitle" : "panel.title");
  const feedback = (notice || command || pending) && (
    <ScheduleFeedback
      t={t}
      notice={notice}
      feedbackElement={feedbackElement}
      command={command}
      pending={pending}
      reconcile={reconcile}
      openSession={context.openSession}
      signal={context.signal}
    />
  );

  return (
    <Panel
      label={title}
      header={<PanelHeader title={title} />}
      controls={<ScheduleControls {...schedules} />}
    >
      <ScheduleReadStatus read={read} liveError={liveError} t={t} />
      {!editorOpen && feedback}
      {edit && (
        <ScheduleEditor {...schedules} edit={edit} feedback={feedback} />
      )}
      {deleteTarget && (
        <ScheduleDeletion
          {...schedules}
          item={deleteTarget}
          feedback={feedback}
        />
      )}
      <PanelSection
        title={t("catalog.title")}
        description={
          page && (
            <CatalogSummary
              summary={summary}
              page={paginated ? cursors.length + 1 : undefined}
              rows={rows}
              t={t}
            />
          )
        }
      >
        <RecordGroup
          variant="list"
          id="items"
          aria-label={t("catalog.title")}
          hidden={!page}
        >
          {page && !matching.length && (
            <ScheduleCatalogEmpty
              t={t}
              filtered={rows.length > 0}
              paginated={paginated}
              onClearFilters={() => {
                filterPage("", UNFILTERED);
                searchElement.current?.focus();
              }}
            />
          )}
          {matching.map((item) => (
            <ScheduleRow
              key={item.id}
              {...schedules}
              item={item}
              openSession={context.openSession}
              signal={context.signal}
            />
          ))}
        </RecordGroup>
        {paginated && (
          <SchedulePager
            t={t}
            cursors={cursors}
            nextCursor={page?.nextCursor}
            loading={read.loading}
            busy={busy}
            onPage={openPage}
          />
        )}
      </PanelSection>
    </Panel>
  );
}
