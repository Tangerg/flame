import { useLayoutEffect, useState } from "react";
import {
  failureText,
  problemText,
  SnapshotStatus,
  useRuntimeSnapshot,
  useSessionOpener,
  type WorkbenchContext,
  type Translate,
} from "@flame/component-sdk";
import type { Outcome, Request } from "@flame/runtime-client/wire";
import {
  bequeathFocus,
  Button,
  Facts,
  formatDuration,
  formatMoment,
  Metadata,
  Notice,
  PanelHeader,
  PanelSection,
  RecordActions,
  RecordBody,
  RecordButton,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordPanel,
  RecordSummary,
} from "@flame/ui";
import { ResearchInbox, useInboxProjects } from "./researchInbox";
import {
  readWorkInboxRuns,
  runAttention,
  type InboxRuns,
} from "./workInboxRuns";

type InboxProps = { context: WorkbenchContext; locale: string; t: Translate };

function requestSummary(request: Request, t: Translate) {
  switch (request.kind) {
    case "approval": {
      const { tool, title = tool.name, targetLabel } = request.options.proposal;
      const action = t("inboxApproval", { tool: title });
      return targetLabel && targetLabel !== title && targetLabel !== tool.name
        ? { title: targetLabel, status: action }
        : { title: action };
    }
    case "question": {
      const { fields } = request.options;
      return {
        title: fields[0]!.prompt,
        status:
          fields.length > 1 && t("inboxQuestions", { count: fields.length }),
      };
    }
    case "planReview": {
      const step = request.options.plan.steps[0];
      const review = t("inboxPlanReview");
      return step
        ? { title: step.description, status: review }
        : { title: review };
    }
    case "unavailable":
      return { title: t("inboxWaiting") };
  }
}

function outcomeDetail(t: Translate, outcome?: Outcome) {
  switch (outcome?.kind) {
    case "failed":
      return problemText(outcome.problem, t);
    case "lost":
      return t(`common.loss.${outcome.lossReason}`);
    case "canceled":
      return outcome.detail;
  }
}

function issueDescription(t: Translate, outcome: Outcome) {
  const text = outcomeDetail(t, outcome);
  return text && <RecordExcerpt>{text}</RecordExcerpt>;
}

function PendingRequest({
  context,
  t,
  locale,
  request,
  session,
  project,
}: InboxProps & { request: Request; session: string; project?: string }) {
  const { open, opening, failure } = useSessionOpener(context, t);
  const { sessionId, runId, rootRunId, itemId, createdAt } = request;
  const { title, status } = requestSummary(request, t);
  return (
    <>
      <RecordButton
        ref={bequeathFocus}
        disabled={!open || opening}
        onClick={() =>
          open?.(sessionId, {
            request: { itemId, childRunId: runId === rootRunId ? null : runId },
          })
        }
      >
        <RecordSummary
          title={
            <bdi>
              <RecordExcerpt>{title}</RecordExcerpt>
            </bdi>
          }
          status={status && <RecordMeta>{status}</RecordMeta>}
          time={
            <time dateTime={createdAt}>{formatMoment(locale, createdAt)}</time>
          }
          description={
            <>
              <bdi>{session}</bdi>
              {project && (
                <>
                  {" "}
                  · <bdi>{project}</bdi>
                </>
              )}
            </>
          }
        />
      </RecordButton>
      {failure && <Notice status="warning">{failure.text}</Notice>}
    </>
  );
}

export function WorkspaceInbox(props: InboxProps) {
  const { context, locale, t } = props;
  const { views } = context;
  const [selected, select] = useState<{
    id: string;
    row?: HTMLElement;
    title?: string;
    projectId?: string;
  }>();
  useLayoutEffect(
    () =>
      views?.subscribeTarget((id) =>
        select((current) =>
          current?.id === id ? current : id ? { id } : undefined,
        ),
      ),
    [views],
  );

  const runs = useRuntimeSnapshot<InboxRuns>(
    context,
    [{ name: "sessions" }, { name: "runs" }, { name: "requests" }],
    (signal, previous) => readWorkInboxRuns(context.runtime, signal, previous),
  );
  const { requests = [], issues = [], failures = [] } = runs.value ?? {};
  const projects = useInboxProjects(context);
  const projectNames = new Map(
    projects.value?.map(({ id, name }) => [id, name]),
  );
  const projectName = (id?: string) => id && projectNames.get(id);
  const untitled = t("common.untitledSession");
  const listed = issues.find(({ id }) => id === selected?.id);
  const complete = runs.value && !failures.length && runs.error === undefined;
  const title = t("workInboxTitle");

  return (
    <RecordPanel
      label={title}
      listPending={!runs.value && runs.error === undefined}
      header={<PanelHeader title={title} />}
      opened={
        selected && {
          id: selected.id,
          row: selected.row,
          title: listed
            ? listed.title || untitled
            : selected.title || selected.id,
          backLabel: t("back"),
          onBack: () => {
            select(undefined);
            views?.replaceTarget?.(null);
          },
          children: (
            <RunReview
              {...props}
              runId={selected.id}
              project={projectName(listed?.projectId ?? selected.projectId)}
              gone={Boolean(complete && !listed)}
            />
          ),
        }
      }
    >
      <SnapshotStatus
        snapshot={runs}
        failed={t("inboxCheckIncomplete")}
        t={t}
      />
      {failures.length > 0 && (
        <Notice
          status="warning"
          title={t(
            runs.value?.stale ? "common.outOfDate" : "inboxCheckIncomplete",
          )}
          action={{
            label: t("common.retry"),
            onClick: runs.reload,
            isPending: runs.loading,
          }}
        >
          {[
            ...new Set(failures.map((failure) => failureText(failure, t))),
          ].join(" ")}
        </Notice>
      )}
      {requests.length > 0 && (
        <PanelSection title={t("inboxRequests")}>
          <RecordGroup variant="list">
            {requests.map(({ request, title, projectId }) => (
              <PendingRequest
                key={request.id}
                {...props}
                request={request}
                session={
                  title === undefined ? request.sessionId : title || untitled
                }
                project={projectName(projectId)}
              />
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {issues.length > 0 && (
        <PanelSection title={t("inboxRuns")}>
          <RecordGroup variant="list">
            {issues.map(({ id, title, projectId, state, at, outcome }) => (
              <RecordButton
                key={id}
                recordId={id}
                ref={bequeathFocus}
                onClick={({ currentTarget }) => {
                  select({
                    id,
                    row: currentTarget,
                    title: title || untitled,
                    projectId,
                  });
                  views?.replaceTarget?.(id);
                }}
              >
                <RecordSummary
                  title={<bdi>{title || untitled}</bdi>}
                  status={
                    <RecordMeta>
                      <RecordMeta
                        tone={outcome.kind === "lost" ? "warning" : "danger"}
                      >
                        {t(state)}
                      </RecordMeta>
                      {projectName(projectId) && (
                        <bdi>{projectName(projectId)}</bdi>
                      )}
                    </RecordMeta>
                  }
                  time={<time dateTime={at}>{formatMoment(locale, at)}</time>}
                  description={issueDescription(t, outcome)}
                />
              </RecordButton>
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {complete && !requests.length && !issues.length && (
        <Metadata>{t("inboxRunsEmpty")}</Metadata>
      )}
      <ResearchInbox {...props} projects={projects} />
    </RecordPanel>
  );
}

function RunReview({
  context,
  t,
  locale,
  runId,
  project,
  gone,
}: InboxProps & { runId: string; project?: string; gone: boolean }) {
  const reading = useRuntimeSnapshot(context, [], async (signal) => {
    const page = await context.runtime.runs.list({ rootRunId: runId }, signal);
    return page.items.find(({ id }) => id === runId) ?? null;
  });
  const { open, opening, failure } = useSessionOpener(context, t);
  const run = reading.value;
  const state = runAttention(run?.outcome);
  const problem = outcomeDetail(t, run?.outcome);
  return (
    <>
      <SnapshotStatus snapshot={reading} failed={t("inboxRunUnread")} t={t} />
      {(gone || run === null) && (
        <Notice status="warning">{t("inboxRunGone")}</Notice>
      )}
      {run && (
        <>
          {!gone && open && (
            <RecordActions>
              <Button
                size="sm"
                variant="tertiary"
                isPending={opening}
                onClick={() => open(run.sessionId, { refreshHistory: true })}
              >
                {t("common.openSession")}
              </Button>
            </RecordActions>
          )}
          {failure && <Notice status="warning">{failure.text}</Notice>}
          <RecordGroup>
            {state && (
              <RecordMeta
                tone={run.outcome?.kind === "lost" ? "warning" : "danger"}
              >
                {t(state)}
              </RecordMeta>
            )}
            {problem && <RecordBody>{problem}</RecordBody>}
            {run.outcome?.kind === "lost" && run.outcome.detail && (
              <RecordBody>{run.outcome.detail}</RecordBody>
            )}
          </RecordGroup>
          <Facts
            layout="rows"
            values={[
              [t("project"), project],
              [
                t("inboxStarted"),
                formatMoment(locale, run.createdAt, "second"),
              ],
              [
                t("inboxFinished"),
                run.finishedAt &&
                  formatMoment(locale, run.finishedAt, "second"),
              ],
              [t("inboxActive"), formatDuration(locale, Number(run.activeMs))],
              [
                t("inboxModel"),
                [run.model.provider, run.model.model].join(" · "),
              ],
              [t("inboxRunId"), run.id],
            ]}
          />
        </>
      )}
    </>
  );
}
