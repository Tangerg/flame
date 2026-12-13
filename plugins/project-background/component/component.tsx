import { useEffect, useState } from "react";
import {
  failureText,
  useContextState,
  useTranslator,
  watchRuntimeTopics,
  type ComponentContext,
  type PluginComponentProps,
} from "@flame/component-sdk";
import {
  mutationSettlementIsUnknown,
  type MutationPromise,
} from "@flame/runtime-client";
import type {
  ProjectBackgroundActivity,
  ProjectBackgroundPolicy,
} from "@flame/runtime-client/wire";
import {
  Button,
  Checkbox,
  Disclosure,
  FormActions,
  FormField,
  FormRow,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  Input,
  Label,
} from "@flame/ui";

import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";

const catalogs = { en, zh, "zh-TW": zhTW, de, es, fr, ja, ko };

type Translation = ReturnType<typeof useTranslator>;
type SaveState =
  | { phase: "saving" }
  | { phase: "failed"; error: unknown }
  | {
      phase: "unconfirmed";
      error: unknown;
      command: MutationPromise<ProjectBackgroundPolicy>;
    };

export function ProjectBackground({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const [projectId, setProjectId] = useState<string>();
  useEffect(
    () => context.views?.subscribeTarget(setProjectId),
    [context.views],
  );
  return (
    <Panel label={t("title")} header={<PanelTitle>{t("title")}</PanelTitle>}>
      {projectId ? (
        <BackgroundWork
          key={projectId}
          context={context}
          projectId={projectId}
          locale={locale}
          t={t}
        />
      ) : (
        <p role="status">{t("chooseProject")}</p>
      )}
    </Panel>
  );
}

function BackgroundWork({
  context,
  projectId,
  locale,
  t,
}: {
  context: ComponentContext;
  projectId: string;
  locale: string;
  t: Translation;
}) {
  const { runtime, signal, track } = context;
  const [activity, setActivity] = useContextState<{
    data?: ProjectBackgroundActivity;
    error?: unknown;
  }>(context);
  const [refresh, setRefresh] = useState(0);
  const [draft, setDraft] = useState<ProjectBackgroundPolicy>();
  const [saveState, setSaveState] = useContextState<SaveState>(context);
  const [openError, setOpenError] = useContextState<string>(context);
  const saving = saveState?.phase === "saving";
  const unconfirmed =
    saveState?.phase === "unconfirmed" ? saveState : undefined;
  const disabled = saving || !!unconfirmed;

  useEffect(() => {
    const subscription = new AbortController();
    const watching = AbortSignal.any([signal, subscription.signal]);
    let reader: AbortController | undefined;
    let reset: ReturnType<typeof setTimeout> | undefined;
    const load = () => {
      reader?.abort();
      clearTimeout(reset);
      const current = (reader = new AbortController());
      const reading = AbortSignal.any([watching, current.signal]);
      void track(() =>
        runtime.projects.background.get(projectId, reading),
      ).then(
        (data) => {
          if (reading.aborted) return;
          setActivity({ data });
          // The daily count changes at its reset without a Runtime event.
          reset = setTimeout(
            load,
            Math.max(0, Date.parse(data.dailyResetAt) - Date.now()),
          );
        },
        (error) => {
          if (!reading.aborted)
            setActivity((current) => ({ ...current, error }));
        },
      );
    };
    void track(() =>
      watchRuntimeTopics(
        runtime,
        { topics: ["projects.changed", "runs.changed"] },
        watching,
        load,
      ),
    ).catch((error) => {
      if (!watching.aborted) setActivity((current) => ({ ...current, error }));
    });
    return () => {
      subscription.abort();
      reader?.abort();
      clearTimeout(reset);
    };
  }, [projectId, runtime, signal, track, setActivity, refresh]);

  async function save(submit: () => MutationPromise<ProjectBackgroundPolicy>) {
    setSaveState({ phase: "saving" });
    let command: MutationPromise<ProjectBackgroundPolicy> | undefined;
    try {
      command = submit();
      await command;
      if (signal.aborted) return;
      setSaveState(undefined);
      setDraft(undefined);
    } catch (error) {
      setSaveState(
        command && mutationSettlementIsUnknown(error)
          ? { phase: "unconfirmed", command, error }
          : { phase: "failed", error },
      );
    }
  }

  async function open(sessionId: string) {
    if (!context.openSession) return;
    setOpenError(undefined);
    try {
      if ((await context.openSession(sessionId)) === "missing")
        setOpenError(t("sessionUnavailable"));
    } catch (error) {
      setOpenError(failureText(error, t("sessionUnavailable")));
    }
  }

  const data = activity?.data;
  const sources = Map.groupBy(data?.recent ?? [], ({ source }) =>
    JSON.stringify([
      source.installationId,
      source.release,
      source.contribution,
      source.name,
      source.id,
    ]),
  );
  const clock = new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "medium",
  });
  return (
    <>
      <PanelSection title={t("settings")}>
        <Metadata>{t("project", { id: projectId })}</Metadata>
        {activity?.error !== undefined && (
          <p role="alert">{failureText(activity.error, t("loadFailed"))}</p>
        )}
        {saveState && saveState.phase !== "saving" && (
          <p role="alert">{failureText(saveState.error, t("saveFailed"))}</p>
        )}
        {data ? (
          <>
            <Metadata>
              {t("usage", {
                active: data.active,
                maxActive: data.policy.maxActive,
                daily: data.admitted,
                maxDaily: data.policy.maxDailyRuns,
              })}
            </Metadata>
            {data.policy.paused && <p>{t("paused")}</p>}
            {draft ? (
              <form
                onSubmit={(event) => {
                  event.preventDefault();
                  if (disabled) return;
                  void save(() =>
                    track((savingSignal) =>
                      runtime.projects.background.setPolicy(
                        { projectId, policy: draft },
                        savingSignal,
                      ),
                    ),
                  );
                }}
              >
                <Checkbox
                  checked={draft.paused}
                  onCheckedChange={(paused) => setDraft({ ...draft, paused })}
                  disabled={disabled}
                >
                  <Checkbox.Content>
                    <Checkbox.Control>
                      <Checkbox.Indicator />
                    </Checkbox.Control>
                    <Label>{t("pause")}</Label>
                  </Checkbox.Content>
                </Checkbox>
                <FormRow>
                  <FormField label={t("maxActive")}>
                    <Input
                      type="number"
                      required
                      value={draft.maxActive}
                      onChange={(event) =>
                        setDraft({
                          ...draft,
                          maxActive: Number(event.target.value),
                        })
                      }
                      disabled={disabled}
                    />
                  </FormField>
                  <FormField label={t("maxDaily")}>
                    <Input
                      type="number"
                      required
                      value={draft.maxDailyRuns}
                      onChange={(event) =>
                        setDraft({
                          ...draft,
                          maxDailyRuns: Number(event.target.value),
                        })
                      }
                      disabled={disabled}
                    />
                  </FormField>
                </FormRow>
                <FormActions label={t("settings")}>
                  {unconfirmed ? (
                    <Button
                      type="button"
                      onClick={() =>
                        void save(() =>
                          track((checking) =>
                            unconfirmed.command.retry({ signal: checking }),
                          ),
                        )
                      }
                      variant="ghost"
                    >
                      {t("recover")}
                    </Button>
                  ) : (
                    <>
                      <Button
                        type="button"
                        onClick={() => setDraft(undefined)}
                        disabled={saving}
                        variant="ghost"
                      >
                        {t("cancel")}
                      </Button>
                      <Button type="submit" variant="ghost" isPending={saving}>
                        {t("save")}
                      </Button>
                    </>
                  )}
                </FormActions>
              </form>
            ) : (
              <Button
                onClick={() => setDraft(data.policy)}
                variant="ghost"
                size="sm"
              >
                {t("settings")}
              </Button>
            )}
          </>
        ) : activity?.error === undefined ? (
          <p role="status">{t("loading")}</p>
        ) : null}
        {activity?.error !== undefined && (
          <Button
            size="sm"
            variant="ghost"
            onClick={() => setRefresh((version) => version + 1)}
          >
            {t("refresh")}
          </Button>
        )}
      </PanelSection>
      {sources.size > 0 && (
        <PanelSection title={t("recent")}>
          {openError && <p role="alert">{openError}</p>}
          {[...sources].map(([key, runs]) => {
            const latest = runs[0]!;
            return (
              <Disclosure key={key}>
                <Disclosure.Heading>
                  <Disclosure.Trigger>
                    {latest.source.title} ({runs.length}) ·{" "}
                    {latest.outcome || latest.status}
                    <Disclosure.Indicator />
                  </Disclosure.Trigger>
                </Disclosure.Heading>
                <Metadata>
                  {latest.source.name} · {latest.source.id}
                </Metadata>
                <Disclosure.Content>
                  <Disclosure.Body>
                    <ul>
                      {runs.map((entry) => (
                        <li key={entry.runId}>
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={
                              entry.status === "retired" || !context.openSession
                            }
                            onClick={() => void open(entry.sessionId)}
                          >
                            {clock.format(new Date(entry.admittedAt))} ·{" "}
                            {entry.outcome || entry.status}
                          </Button>
                          <Metadata>
                            {entry.source.title} · {entry.source.version} ·{" "}
                            {entry.runId}
                          </Metadata>
                        </li>
                      ))}
                    </ul>
                    <Metadata>
                      {latest.source.installationId} ·{" "}
                      {latest.source.contribution} · {latest.source.release}
                    </Metadata>
                  </Disclosure.Body>
                </Disclosure.Content>
              </Disclosure>
            );
          })}
        </PanelSection>
      )}
    </>
  );
}
