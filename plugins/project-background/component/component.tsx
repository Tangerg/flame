import { useEffect, useState } from "react";
import {
  failureText,
  useContextState,
  useTranslator,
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
  FormActions,
  FormField,
  FormRow,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  TextArea,
  TextField,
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
type Draft = Omit<ProjectBackgroundPolicy, "pullRequests"> & {
  pullRequestsText: string;
};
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
  t,
}: {
  context: ComponentContext;
  projectId: string;
  t: Translation;
}) {
  const { runtime, signal, track } = context;
  const [activity, setActivity] = useContextState<{
    data?: ProjectBackgroundActivity;
    error?: unknown;
  }>(context);
  const [refresh, setRefresh] = useState(0);
  const [draft, setDraft] = useState<Draft>();
  const [saveState, setSaveState] = useContextState<SaveState>(context);
  const [openError, setOpenError] = useContextState<string>(context);
  const saving = saveState?.phase === "saving";
  const unconfirmed =
    saveState?.phase === "unconfirmed" ? saveState : undefined;
  const disabled = saving || !!unconfirmed;

  useEffect(() => {
    const controller = new AbortController();
    const reading = AbortSignal.any([signal, controller.signal]);
    let pending = false;
    const load = async () => {
      if (pending || reading.aborted) return;
      pending = true;
      try {
        const data = await track(() =>
          runtime.projects.background.get(projectId, reading),
        );
        if (!reading.aborted) setActivity({ data });
      } catch (error) {
        if (!reading.aborted) setActivity((current) => ({ ...current, error }));
      } finally {
        pending = false;
      }
    };
    void load();
    const interval = setInterval(() => void load(), 5_000);
    return () => {
      clearInterval(interval);
      controller.abort();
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
      setRefresh((version) => version + 1);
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
                  const { pullRequestsText, ...policy } = draft;
                  void save(() =>
                    track((savingSignal) =>
                      runtime.projects.background.setPolicy(
                        {
                          projectId,
                          policy: {
                            ...policy,
                            pullRequests: pullRequestsText
                              .split("\n")
                              .map((ref) => ref.trim())
                              .filter(Boolean),
                          },
                        },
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
                  label={t("pause")}
                />
                <FormRow>
                  <FormField label={t("maxActive")}>
                    <TextField
                      type="number"
                      min={1}
                      max={32}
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
                    <TextField
                      type="number"
                      min={1}
                      max={1000}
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
                <FormField label={t("pullRequests")}>
                  <TextArea
                    value={draft.pullRequestsText}
                    onChange={(event) =>
                      setDraft({
                        ...draft,
                        pullRequestsText: event.target.value,
                      })
                    }
                    placeholder="owner/repo#42"
                    disabled={disabled}
                  />
                </FormField>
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
                    >
                      {t("recover")}
                    </Button>
                  ) : (
                    <>
                      <Button
                        type="button"
                        onClick={() => setDraft(undefined)}
                        disabled={saving}
                      >
                        {t("cancel")}
                      </Button>
                      <Button type="submit" pending={saving}>
                        {t("save")}
                      </Button>
                    </>
                  )}
                </FormActions>
              </form>
            ) : (
              <Button
                size="sm"
                onClick={() => {
                  const { pullRequests, ...policy } = data.policy;
                  setDraft({
                    ...policy,
                    pullRequestsText: pullRequests.join("\n"),
                  });
                }}
              >
                {t("settings")}
              </Button>
            )}
          </>
        ) : activity?.error === undefined ? (
          <p role="status">{t("loading")}</p>
        ) : null}
        <Button
          size="sm"
          variant="ghost"
          onClick={() => setRefresh((version) => version + 1)}
        >
          {t("refresh")}
        </Button>
      </PanelSection>
      {data && data.policy.pullRequests.length > 0 && (
        <PanelSection title={t("pullRequests")}>
          <ul>
            {data.policy.pullRequests.map((ref) => (
              <li key={ref}>{ref}</li>
            ))}
          </ul>
        </PanelSection>
      )}
      {data && data.recent.length > 0 && (
        <PanelSection title={t("recent")}>
          {openError && <p role="alert">{openError}</p>}
          <ul>
            {data.recent.map((entry) => (
              <li key={entry.runId}>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={entry.status === "retired" || !context.openSession}
                  onClick={() => void open(entry.sessionId)}
                >
                  {entry.source.title}
                </Button>
                <Metadata>
                  {entry.source.name} · {entry.source.version} ·{" "}
                  {entry.outcome || entry.status}
                </Metadata>
              </li>
            ))}
          </ul>
        </PanelSection>
      )}
    </>
  );
}
