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
import type { Background, BackgroundPolicy } from "@flame/runtime-client/wire";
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
      command: MutationPromise<BackgroundPolicy>;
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
    data?: Background;
    cursor?: string;
    error?: unknown;
  }>(context);
  const [cursors, setCursors] = useState<string[]>([]);
  const cursor = cursors.at(-1);
  const [refresh, setRefresh] = useState(0);
  const [draft, setDraft] = useState<BackgroundPolicy>();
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
    const load = () => {
      reader?.abort();
      const current = (reader = new AbortController());
      const reading = AbortSignal.any([watching, current.signal]);
      void track(() =>
        runtime.projects.background({ projectId, cursor }, reading),
      ).then(
        (data) => {
          if (reading.aborted) return;
          setActivity({ data, cursor });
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
        {
          topics: [{ name: "background", projectId }],
        },
        watching,
        load,
      ),
    ).catch((error) => {
      if (!watching.aborted) setActivity((current) => ({ ...current, error }));
    });
    return () => {
      subscription.abort();
      reader?.abort();
    };
  }, [projectId, runtime, signal, track, setActivity, refresh, cursor]);

  async function save(submit: () => MutationPromise<BackgroundPolicy>) {
    setSaveState({ phase: "saving" });
    let command: MutationPromise<BackgroundPolicy> | undefined;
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
  const next = activity?.cursor === cursor ? data?.recent.next : undefined;
  const sources = Map.groupBy(data?.recent.items ?? [], ({ trigger }) =>
    JSON.stringify([
      trigger.source.installationId,
      trigger.source.release,
      trigger.source.contributionId,
      trigger.event,
      trigger.occurrenceId,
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
                daily: data.admittedToday,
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
                      runtime.projects.setBackground(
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
      {(sources.size > 0 || cursor) && (
        <PanelSection title={t("recent")}>
          {openError && <p role="alert">{openError}</p>}
          {[...sources].map(([key, runs]) => {
            const latest = runs[0]!;
            return (
              <Disclosure key={key}>
                <Disclosure.Heading>
                  <Disclosure.Trigger>
                    {latest.trigger.event} ({runs.length}) ·{" "}
                    {latest.outcome?.kind ?? latest.status}
                    <Disclosure.Indicator />
                  </Disclosure.Trigger>
                </Disclosure.Heading>
                <Metadata>{latest.trigger.occurrenceId}</Metadata>
                <Disclosure.Content>
                  <Disclosure.Body>
                    <ul>
                      {runs.map((entry) => (
                        <li key={entry.runId}>
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={!context.openSession}
                            onClick={() => void open(entry.sessionId)}
                          >
                            {clock.format(new Date(entry.admittedAt))} ·{" "}
                            {entry.outcome?.kind ?? entry.status}
                          </Button>
                          <Metadata>
                            {entry.trigger.event} ·{" "}
                            {entry.trigger.occurrenceVersion} · {entry.runId}
                          </Metadata>
                        </li>
                      ))}
                    </ul>
                    <Metadata>
                      {latest.trigger.source.installationId} ·{" "}
                      {latest.trigger.source.contributionId} ·{" "}
                      {latest.trigger.source.release}
                    </Metadata>
                  </Disclosure.Body>
                </Disclosure.Content>
              </Disclosure>
            );
          })}
          {(cursor || next) && (
            <FormActions label={t("recent")}>
              <Button
                size="sm"
                variant="ghost"
                disabled={!cursor}
                onClick={() => setCursors((history) => history.slice(0, -1))}
              >
                {t("previousPage")}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                disabled={!next}
                onClick={() => {
                  if (next) setCursors([...cursors, next]);
                }}
              >
                {t("nextPage")}
              </Button>
            </FormActions>
          )}
        </PanelSection>
      )}
    </>
  );
}
