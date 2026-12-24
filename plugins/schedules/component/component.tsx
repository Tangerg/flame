import * as stylex from "@stylexjs/stylex";
import { useEffect, useState } from "react";
import {
  CommandActivity,
  defineComponent,
  type PluginComponentProps,
} from "@flame/component-sdk";
import { Notice, Panel, PanelHeader, RecordGroup, vocab } from "@flame/ui";
import {
  useSchedules,
  useScheduleTranslation,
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
  refresh,
  liveError,
  t,
}: Pick<ScheduleState, "read" | "refresh" | "liveError" | "t">) {
  return (
    <>
      {read.loading && !read.accepted && <p role="status">{t("reading")}</p>}
      {read.error && (
        <Notice
          status="danger"
          title={t(read.accepted ? "read.errorRetained" : "read.error")}
          action={{ label: t("refresh"), onClick: () => void refresh() }}
        >
          {read.error}
        </Notice>
      )}
      {liveError && (
        <Notice status="warning" title={t("live.error")}>
          {liveError}
        </Notice>
      )}
    </>
  );
}

type SchedulePanelProps = PluginComponentProps & {
  observation: CommandActivity<Command>;
};

function defineScheduleCatalog(projectScoped: boolean) {
  return defineComponent((source) => {
    const observation = new CommandActivity<Command>(source.signal);
    return (props) =>
      projectScoped ? (
        <ProjectCatalog {...props} observation={observation} />
      ) : (
        <SchedulesPanel {...props} observation={observation} />
      );
  });
}

export const Schedules = defineScheduleCatalog(false);
export const ProjectSchedules = defineScheduleCatalog(true);

function ProjectCatalog(props: SchedulePanelProps) {
  const { context, locale } = props;
  const t = useScheduleTranslation(locale);
  const [projectId, setProjectId] = useState<string>();
  useEffect(
    () => context.views?.subscribeTarget(setProjectId),
    [context.views],
  );
  return projectId ? (
    <SchedulesPanel key={projectId} {...props} projectId={projectId} />
  ) : (
    <p role="status">{t("panel.chooseProject")}</p>
  );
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
    outcome,
    searchElement,
    filterPage,
    read,
    busy,
    openPage,
    pagePosition,
    edit,
    deleteTarget,
    page,
    rows,
    matching,
  } = schedules;
  const cursors = read.accepted?.cursors ?? [];
  const paginated = Boolean(cursors.length) || Boolean(page?.nextCursor);
  const title = t(projectId ? "panel.projectTitle" : "panel.title");
  const feedback = (
    <ScheduleFeedback
      {...schedules}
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
      <p role="status" {...stylex.props(vocab.spoken)}>
        {outcome?.kind === "completed" && outcome.text}
      </p>
      <ScheduleReadStatus {...schedules} />
      {!edit && !deleteTarget && feedback}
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
      <RecordGroup variant="list" id="items" aria-label={title} hidden={!page}>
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
          position={pagePosition}
          cursors={cursors}
          nextCursor={page?.nextCursor}
          loading={read.loading}
          busy={busy}
          onPage={openPage}
        />
      )}
    </Panel>
  );
}
