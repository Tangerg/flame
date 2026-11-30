import { useEffect, useState } from "react";
import {
  failureText,
  watchRuntimeTopics,
  type ComponentContext,
  type Translate,
} from "@flame/component-sdk";
import type { ProjectBackgroundActivity } from "@flame/runtime-client/wire";
import { Button, Metadata, PanelSection, RecordGroup } from "@flame/ui";
import { projectNumber } from "@frame/sdk/json";
import type { MethodOutputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { researchTarget, type ResearchTarget } from "./researchTarget";

type Claims = MethodOutputs["flame.knowledgebase/list-claims.v1"];
type Materials = MethodOutputs["flame.knowledgebase/list.v1"];
const needsAttention = new Map([
  ["failed", "inboxFailed"],
  ["timedOut", "inboxTimedOut"],
  ["lost", "inboxLost"],
]);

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
  const [reload, setReload] = useState(0);
  const [activity, setActivity] = useState<ProjectBackgroundActivity>();
  const [readError, setReadError] = useState<string>();
  const [navigationError, setNavigationError] = useState<string>();
  useEffect(() => {
    const subscription = new AbortController();
    const signal = AbortSignal.any([subscription.signal, context.signal]);
    void context.track(() =>
      watchRuntimeTopics(
        context.runtime,
        { topics: ["runs.changed", "projects.changed"] },
        signal,
        () => setReload((revision) => revision + 1),
      ).catch((cause) => {
        if (!signal.aborted) setReadError(failureText(cause));
      }),
    );
    return () => subscription.abort();
  }, [context]);
  useEffect(() => {
    const reader = new AbortController();
    const signal = AbortSignal.any([reader.signal, context.signal]);
    void context
      .track(() => context.runtime.projects.background.get(project, signal))
      .then(
        (snapshot) => {
          if (signal.aborted) return;
          setReadError(undefined);
          setActivity(snapshot);
        },
        (cause) => {
          if (signal.aborted) return;
          setActivity(undefined);
          setReadError(failureText(cause));
        },
      );
    return () => reader.abort();
  }, [context, project, reload]);

  const pending =
    activity?.recent.flatMap((run) => {
      const state =
        run.status === "waiting"
          ? "inboxWaiting"
          : needsAttention.get(run.outcome ?? "");
      return state ? [{ ...run, state }] : [];
    }) ?? [];
  const decisions = claims.filter((claim) => claim.state !== "current");
  const sources = materials.flatMap((material) =>
    (material.pdf?.gaps ?? []).map((page) => ({
      material,
      page: projectNumber(page),
    })),
  );
  const { views, component, openSession } = context;
  function open(target: ResearchTarget, origin: HTMLElement) {
    views?.open(component.componentId, researchTarget(target), origin);
  }
  if (
    !readError &&
    !navigationError &&
    !activity?.policy.paused &&
    !decisions.length &&
    !sources.length &&
    !pending.length
  )
    return null;

  return (
    <PanelSection title={t("inboxTitle")}>
      {readError && <Metadata role="alert">{readError}</Metadata>}
      {navigationError && <Metadata role="alert">{navigationError}</Metadata>}
      {activity?.policy.paused && <Metadata>{t("inboxPaused")}</Metadata>}
      {decisions.map((claim) => (
        <RecordGroup key={claim.id}>
          <Button
            onClick={(event) =>
              open(
                {
                  project,
                  claim: claim.id,
                  revision: projectNumber(claim.revision),
                },
                event.currentTarget,
              )
            }
          >
            {claim.statement ?? claim.id}
          </Button>
          <Metadata>{t(claim.state)}</Metadata>
        </RecordGroup>
      ))}
      {sources.map(({ material, page }) => (
        <RecordGroup key={`${material.id}:${page}`}>
          <Button
            onClick={(event) =>
              open(
                {
                  project,
                  material: material.id,
                  revision: projectNumber(material.revision),
                  page,
                },
                event.currentTarget,
              )
            }
          >
            {material.title} · {t("inboxGap", { page })}
          </Button>
        </RecordGroup>
      ))}
      {pending.map(({ runId, sessionId, source, state }) => (
        <RecordGroup key={runId}>
          <Button
            disabled={!openSession}
            onClick={() => {
              setNavigationError(undefined);
              void openSession?.(sessionId, { refreshHistory: true }).then(
                (outcome) => {
                  if (outcome === "missing" && !context.signal.aborted)
                    setNavigationError(t("inboxSessionMissing"));
                },
                (cause) => {
                  if (!context.signal.aborted)
                    setNavigationError(failureText(cause));
                },
              );
            }}
          >
            {source.title}
          </Button>
          <Metadata>
            {t(state)} · {source.name} · {runId}
          </Metadata>
        </RecordGroup>
      ))}
    </PanelSection>
  );
}
