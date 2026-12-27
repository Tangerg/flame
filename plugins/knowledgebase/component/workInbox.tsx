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
import { ResearchInbox } from "./researchInbox";
import {
  readWorkInboxRuns,
  runAttention,
  type InboxRuns,
} from "./workInboxRuns";

type InboxProps = { context: WorkbenchContext; locale: string; t: Translate };

function requestLabel(request: Request, t: Translate) {
  switch (request.kind) {
    case "approval": {
      const { tool, title = tool.name } = request.options.proposal;
      return t("inboxApproval", { tool: title });
    }
    case "question":
      return request.options.fields[0]!.prompt;
    case "planReview":
      return t("inboxPlanReview");
    case "unavailable":
      return t("inboxWaiting");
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
  title,
}: InboxProps & { request: Request; title?: string }) {
  const { open, opening, failure } = useSessionOpener(context, t);
  const { sessionId, runId, rootRunId, itemId, createdAt } = request;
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
          title={<bdi>{requestLabel(request, t)}</bdi>}
          time={
            <time dateTime={createdAt}>{formatMoment(locale, createdAt)}</time>
          }
          description={
            <bdi>
              {title === undefined
                ? sessionId
                : title || t("common.untitledSession")}
            </bdi>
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
            ? listed.title || t("common.untitledSession")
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
            {requests.map(({ request, title }) => (
              <PendingRequest
                key={request.id}
                {...props}
                request={request}
                title={title}
              />
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {issues.length > 0 && (
        <PanelSection title={t("inboxRuns")}>
          <RecordGroup variant="list">
            {issues.map(({ id, state, title, at, outcome }) => (
              <RecordButton
                key={id}
                recordId={id}
                ref={bequeathFocus}
                onClick={({ currentTarget }) => {
                  select({ id, row: currentTarget, title });
                  views?.replaceTarget?.(id);
                }}
              >
                <RecordSummary
                  title={<bdi>{title || t("common.untitledSession")}</bdi>}
                  status={
                    <RecordMeta
                      tone={outcome.kind === "lost" ? "warning" : "danger"}
                    >
                      {t(state)}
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
      <ResearchInbox {...props} />
    </RecordPanel>
  );
}

function RunReview({
  context,
  t,
  locale,
  runId,
  gone,
}: InboxProps & { runId: string; gone: boolean }) {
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
