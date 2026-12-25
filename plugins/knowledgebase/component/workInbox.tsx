import { useCallback, useEffect, useState } from "react";
import {
  failureText,
  problemText,
  type WorkbenchContext,
  type Translate,
} from "@flame/component-sdk";
import { asSessionId } from "@flame/runtime-client";
import type { Outcome } from "@flame/runtime-client/wire";
import {
  Disclosure,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  RecordBody,
  RecordButton,
  RecordGroup,
  RecordSummary,
  SkeletonList,
  SkeletonText,
} from "@flame/ui";
import { projectNumber } from "@frame/sdk/json";
import {
  projectTopics,
  researchTopics,
  runTopics,
  useInboxRead,
} from "./inboxRead";
import { useResearchOperations } from "./operations";
import {
  InboxSessionLink,
  ResearchNoticeRows,
  researchNotices,
} from "./researchInbox";
import { readWorkInboxRuns, runAttention } from "./workInboxRuns";
import { researchTarget } from "./researchTarget";
import { listWork, readWork } from "./work";

type InboxProps = { context: WorkbenchContext; t: Translate };

function outcomeDetail(t: Translate, outcome?: Outcome) {
  switch (outcome?.kind) {
    case "failed":
    case "timedOut":
      return problemText(outcome.problem, t);
    case "canceled":
    case "lost":
      return outcome.detail;
  }
}

export function WorkspaceInbox({ context, t }: InboxProps) {
  const [selected, select] = useState("");
  useEffect(() => context.views?.subscribeTarget(select), [context.views]);

  const readRuns = useCallback(
    (signal: AbortSignal) => readWorkInboxRuns(context.runtime, signal),
    [context.runtime],
  );
  const readProjects = useCallback(
    (signal: AbortSignal) =>
      context.runtime.projects
        .list({ archived: false }, signal)
        .autoPagingToArray(),
    [context.runtime],
  );
  const runs = useInboxRead(context, runTopics, readRuns);
  const projects = useInboxRead(context, projectTopics, readProjects);
  const hasRuns = Boolean(
    runs.value?.requests.length || runs.value?.issues.length,
  );
  const failed = runs.error === undefined ? runs.value?.failures : [runs.error];
  const failures = [
    ...new Set(failed?.map((failure) => failureText(failure, t))),
  ];

  return (
    <Panel
      label={t("workInboxTitle")}
      header={<PanelTitle>{t("workInboxTitle")}</PanelTitle>}
    >
      <PanelSection title={t("inboxRuns")}>
        {selected && (
          <RunReview key={selected} runId={selected} context={context} t={t} />
        )}
        {failures.length > 0 && (
          <>
            <Metadata role="status">{t("inboxCheckIncomplete")}</Metadata>
            <Disclosure>
              <Disclosure.Heading>
                <Disclosure.Trigger>
                  {t("inboxErrorDetails")}
                  <Disclosure.Indicator />
                </Disclosure.Trigger>
              </Disclosure.Heading>
              <Disclosure.Content>
                <Disclosure.Body>
                  {failures.map((failure) => (
                    <Metadata key={failure}>{failure}</Metadata>
                  ))}
                </Disclosure.Body>
              </Disclosure.Content>
            </Disclosure>
          </>
        )}
        <RecordGroup variant="list" hidden={!hasRuns}>
          {runs.value?.requests.map(
            ({ sessionId, title, childRunId, request }) => (
              <InboxSessionLink
                key={request.id}
                context={context}
                sessionId={sessionId}
                label={
                  request.kind === "approval"
                    ? t("inboxApproval", {
                        tool: request.options.proposal.tool.name,
                      })
                    : request.prompt || t("inboxWaiting")
                }
                description={title}
                request={{ itemId: request.itemId, childRunId }}
                t={t}
              />
            ),
          )}
          {runs.value?.issues.map(({ run, state, title }) => (
            <RecordButton
              key={run.id}
              disabled={!context.views}
              aria-current={selected === run.id || undefined}
              onClick={({ currentTarget }) =>
                context.views?.open(
                  context.component.componentId,
                  run.id,
                  currentTarget,
                )
              }
            >
              <RecordSummary
                title={<bdi>{title || run.id}</bdi>}
                description={`${t(state)} · ${run.model.provider} · ${run.model.model}`}
              />
            </RecordButton>
          ))}
        </RecordGroup>
        {!failures.length && !hasRuns && (
          <Metadata>{t(runs.value ? "inboxEmpty" : "inboxChecking")}</Metadata>
        )}
      </PanelSection>
      <PanelSection title={t("inboxProjects")}>
        {projects.error !== undefined && (
          <Metadata role="alert">{failureText(projects.error, t)}</Metadata>
        )}
        {projects.value?.map((project) => (
          <Disclosure key={project.id}>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                {project.name}
                <Disclosure.Indicator />
              </Disclosure.Trigger>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                <ProjectReview context={context} project={project.id} t={t} />
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        ))}
        {projects.error === undefined &&
          !projects.value?.length &&
          (projects.value ? (
            <Metadata>{t("inboxNoProjects")}</Metadata>
          ) : (
            <SkeletonList label={t("common.loading")} />
          ))}
      </PanelSection>
    </Panel>
  );
}

function RunReview({ context, t, runId }: InboxProps & { runId: string }) {
  const read = useCallback(
    async (signal: AbortSignal) => {
      const page = await context.runtime.runs.list(
        { rootRunId: runId },
        signal,
      );
      const run = page.items.find((value) => value.id === runId);
      if (!run) throw new Error("selected run is no longer present");
      const session = await context.runtime.sessions.get(
        asSessionId(run.sessionId),
        signal,
      );
      return { run, session };
    },
    [context.runtime, runId],
  );
  const { value, error } = useInboxRead(context, runTopics, read);
  if (error !== undefined)
    return <Metadata role="alert">{failureText(error, t)}</Metadata>;
  if (!value) return <SkeletonText label={t("common.loading")} />;
  const { run, session } = value;
  const state = runAttention(run.status, run.outcome?.kind);
  const problem = outcomeDetail(t, run.outcome);
  return (
    <RecordGroup>
      <RecordBody>
        {session.card.session.title || session.card.session.id} · {run.id}
      </RecordBody>
      {state && <Metadata>{t(state)}</Metadata>}
      {problem && <RecordBody>{problem}</RecordBody>}
      <InboxSessionLink
        context={context}
        sessionId={run.sessionId}
        label={t("inboxOpenSession")}
        t={t}
      />
    </RecordGroup>
  );
}

function ProjectReview({
  context,
  project,
  t,
}: InboxProps & { project: string }) {
  const operations = useResearchOperations(context);
  const read = useCallback(
    async (signal: AbortSignal) => {
      const [claims, materials, background, revisions] = await Promise.all([
        operations.query(
          "flame.knowledgebase/list-claims.v1",
          { project },
          signal,
        ),
        operations.query("flame.knowledgebase/list.v1", { project }, signal),
        context.runtime.projects.background({ projectId: project }, signal),
        operations.query(listWork, { project }, signal),
      ]);
      const work = await Promise.all(
        revisions.map(({ id, revision }) =>
          operations.query(readWork, { project, id, revision }, signal),
        ),
      );
      return { claims, materials, background, work };
    },
    [context.runtime, operations, project],
  );
  const { value, error } = useInboxRead(context, researchTopics, read);
  if (error !== undefined)
    return <Metadata role="alert">{failureText(error, t)}</Metadata>;
  if (!value) return <SkeletonText label={t("common.loading")} />;
  const notices = researchNotices(project, value.claims, value.materials, t);
  for (const work of value.work) {
    if (!work.title) continue;
    notices.push({
      title: work.title,
      status: t(
        work.state === "current" ? "inboxWorkAccepted" : "inboxWorkRecheck",
      ),
      target: researchTarget({
        project,
        work: work.id,
        revision: projectNumber(work.revision),
      }),
    });
  }
  return (
    <>
      {value.background.policy.paused && (
        <Metadata>{t("inboxPaused")}</Metadata>
      )}
      <ResearchNoticeRows context={context} notices={notices} />
      {!value.background.policy.paused && !notices.length && (
        <Metadata>{t("inboxEmpty")}</Metadata>
      )}
    </>
  );
}
