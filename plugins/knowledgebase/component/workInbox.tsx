import { useCallback, useEffect, useState } from "react";
import type { ComponentContext, Translate } from "@flame/component-sdk";
import { asRunId, asSessionId } from "@flame/runtime-client";
import type { RunOutcome, RunRef } from "@flame/runtime-client/wire";
import {
  Button,
  Disclosure,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  RecordBody,
  RecordGroup,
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
  runAttention,
} from "./researchInbox";
import { researchTarget } from "./researchTarget";
import { listWork, readWork } from "./work";

type InboxProps = { context: ComponentContext; t: Translate };

function attention(run: RunRef) {
  return run.outcome?.unresolvedEffects?.length
    ? "inboxUnconfirmed"
    : runAttention(run.status, run.outcome?.type);
}

function outcomeDetail(outcome?: RunOutcome) {
  switch (outcome?.type) {
    case "failed":
    case "timedOut":
      return outcome.error.detail;
    case "canceled":
      return outcome.detail;
    case "lost":
      return outcome.loss.detail;
  }
}

export function WorkspaceInbox({ context, t }: InboxProps) {
  const [selected, select] = useState("");
  useEffect(() => context.views?.subscribeTarget(select), [context.views]);

  const readRuns = useCallback(
    async (signal: AbortSignal) => {
      const [waiting, recent, sessions] = await Promise.all([
        context.runtime.runs
          .list({ statuses: ["waiting"] }, signal)
          .autoPagingToArray(),
        context.runtime.runs.list({ statuses: ["finished"] }, signal),
        context.runtime.sessions.list({}, signal),
      ]);
      const titles = new Map(sessions.data.map(({ id, title }) => [id, title]));
      const runs = new Map(
        [...waiting, ...recent.data].map((run) => [run.id, run]),
      );
      return [...runs.values()].flatMap((run) => {
        const state = attention(run);
        return state ? [{ run, state, title: titles.get(run.sessionId) }] : [];
      });
    },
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

  return (
    <Panel
      label={t("workInboxTitle")}
      header={<PanelTitle>{t("workInboxTitle")}</PanelTitle>}
    >
      <PanelSection title={t("inboxRuns")}>
        {selected && (
          <RunReview key={selected} runId={selected} context={context} t={t} />
        )}
        {runs.error && <Metadata role="alert">{runs.error}</Metadata>}
        {runs.value?.map(({ run, state, title }) => (
          <RecordGroup key={run.id}>
            <Button
              onClick={(event) =>
                context.views?.open(
                  context.component.componentId,
                  run.id,
                  event.currentTarget,
                )
              }
            >
              {title || run.id}
            </Button>
            <Metadata>
              {t(state)} · {run.provider} · {run.model}
            </Metadata>
          </RecordGroup>
        ))}
        {!runs.error && !runs.value?.length && (
          <Metadata>{t(runs.value ? "inboxEmpty" : "loading")}</Metadata>
        )}
      </PanelSection>
      <PanelSection title={t("inboxProjects")}>
        {projects.error && <Metadata role="alert">{projects.error}</Metadata>}
        {projects.value?.map((project) => (
          <Disclosure key={project.id} title={project.name}>
            <ProjectReview context={context} project={project.id} t={t} />
          </Disclosure>
        ))}
        {!projects.error && !projects.value?.length && (
          <Metadata>{t(projects.value ? "inboxEmpty" : "loading")}</Metadata>
        )}
      </PanelSection>
    </Panel>
  );
}

function RunReview({ context, t, runId }: InboxProps & { runId: string }) {
  const read = useCallback(
    async (signal: AbortSignal) => {
      const run = await context.runtime.runs.get(asRunId(runId), signal);
      const session = await context.runtime.sessions.get(
        asSessionId(run.sessionId),
        signal,
      );
      return { run, session };
    },
    [context.runtime, runId],
  );
  const { value, error } = useInboxRead(context, runTopics, read);
  if (error) return <Metadata role="alert">{error}</Metadata>;
  if (!value) return <Metadata>{t("loading")}</Metadata>;
  const { run, session } = value;
  const state = attention(run);
  const problem = outcomeDetail(run.outcome);
  return (
    <RecordGroup>
      <RecordBody>
        {session.title || session.id} · {run.id}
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
        context.runtime.projects.background.get(project, signal),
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
  if (error) return <Metadata role="alert">{error}</Metadata>;
  if (!value) return <Metadata>{t("loading")}</Metadata>;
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
