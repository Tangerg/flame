import { useCallback, useState } from "react";
import {
  failureText,
  type ComponentContext,
  type ComponentSessionOpenOptions,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  Metadata,
  PanelSection,
  RecordButton,
  RecordGroup,
  RecordSummary,
} from "@flame/ui";
import { projectNumber } from "@frame/sdk/json";
import type { MethodOutputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { researchTarget, researchView } from "./researchTarget";
import { projectRunTopics, useInboxRead } from "./inboxRead";

type Claims = MethodOutputs["flame.knowledgebase/list-claims.v1"];
type Materials = MethodOutputs["flame.knowledgebase/list.v1"];
const needsAttention = new Map([
  ["failed", "inboxFailed"],
  ["timedOut", "inboxTimedOut"],
  ["lost", "inboxLost"],
]);

export function runAttention(status: string, outcome?: string) {
  return status === "waiting"
    ? "inboxWaiting"
    : needsAttention.get(outcome ?? "");
}

type ResearchNotice = { target: string; title: string; status?: string };

export function researchNotices(
  project: string,
  claims: Claims,
  materials: Materials,
  t: Translate,
): ResearchNotice[] {
  return [
    ...claims
      .filter(({ state }) => state !== "current")
      .map((claim) => ({
        target: researchTarget({
          project,
          claim: claim.id,
          revision: projectNumber(claim.revision),
        }),
        title: claim.statement ?? claim.id,
        status: t(claim.state),
      })),
    ...materials.flatMap((material) =>
      (material.missingPdfPages ?? []).map((value) => {
        const page = projectNumber(value);
        return {
          target: researchTarget({
            project,
            material: material.id,
            revision: projectNumber(material.revision),
            page,
          }),
          title: material.title,
          status: t("inboxGap", { page }),
        };
      }),
    ),
  ];
}

export function ResearchNoticeRows({
  context,
  notices,
}: {
  context: ComponentContext;
  notices: ResearchNotice[];
}) {
  return (
    <RecordGroup variant="list" hidden={!notices.length}>
      {notices.map(({ target, title, status }) => (
        <RecordButton
          key={target}
          disabled={!context.views}
          onClick={(event) =>
            context.views?.open(researchView, target, event.currentTarget)
          }
        >
          <RecordSummary title={title} description={status} />
        </RecordButton>
      ))}
    </RecordGroup>
  );
}

export function InboxSessionLink({
  context,
  sessionId,
  label,
  description,
  interrupt,
  t,
}: {
  context: ComponentContext;
  sessionId: string;
  label: string;
  description?: string;
  interrupt?: ComponentSessionOpenOptions["interrupt"];
  t: Translate;
}) {
  const { openSession, signal } = context;
  const [error, setError] = useState<string>();
  const open = () => {
    setError(undefined);
    void openSession?.(
      sessionId,
      interrupt ? { interrupt } : { refreshHistory: true },
    ).then(
      (outcome) => {
        if (outcome === "missing" && !signal.aborted)
          setError(t("inboxSessionMissing"));
      },
      (cause) => {
        if (!signal.aborted) setError(failureText(cause));
      },
    );
  };
  return (
    <>
      {description ? (
        <RecordButton disabled={!openSession} onClick={open}>
          <RecordSummary
            title={<bdi>{label}</bdi>}
            description={<bdi>{description}</bdi>}
          />
        </RecordButton>
      ) : (
        <Button disabled={!openSession} onClick={open} variant="ghost">
          {label}
        </Button>
      )}
      {error && <Metadata role="alert">{error}</Metadata>}
    </>
  );
}

export function ResearchInbox({
  context,
  project,
  claims,
  materials,
  t,
}: {
  context: ComponentContext;
  project: string;
  claims: Claims;
  materials: Materials;
  t: Translate;
}) {
  const read = useCallback(
    (signal: AbortSignal) =>
      context.runtime.projects.background.get(project, signal),
    [context.runtime, project],
  );
  const { value: activity, error: readError } = useInboxRead(
    context,
    projectRunTopics,
    read,
  );

  const pending =
    activity?.recent.flatMap((run) => {
      const state = runAttention(run.status, run.outcome);
      return state ? [{ ...run, state }] : [];
    }) ?? [];
  const notices = researchNotices(project, claims, materials, t);
  if (
    !readError &&
    !activity?.policy.paused &&
    !notices.length &&
    !pending.length
  )
    return null;

  return (
    <PanelSection title={t("inboxTitle")}>
      {readError && <Metadata role="alert">{readError}</Metadata>}
      {activity?.policy.paused && <Metadata>{t("inboxPaused")}</Metadata>}
      <ResearchNoticeRows context={context} notices={notices} />
      {pending.map(({ runId, sessionId, source, state }) => (
        <RecordGroup key={runId}>
          <InboxSessionLink
            context={context}
            sessionId={sessionId}
            label={source.title}
            t={t}
          />
          <Metadata>
            {t(state)} · {source.name} · {runId}
          </Metadata>
        </RecordGroup>
      ))}
    </PanelSection>
  );
}
