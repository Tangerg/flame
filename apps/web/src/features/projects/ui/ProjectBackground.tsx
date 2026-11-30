import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Button,
  Checkbox,
  FormActions,
  FormField,
  FormRow,
  Metadata,
  PanelSection,
  TextField,
} from "@flame/ui";
import { mutationSettlementIsUnknown, type MutationPromise } from "@flame/runtime-client";
import { type ProjectBackgroundPolicy } from "@flame/runtime-client/wire";
import { useProjectsAccess } from "@/features/projects/application/projectsContext";
import { type ProjectSummary } from "@/features/projects/application/projectQueries";
import { useT } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import { SystemMessage } from "@/ui/atoms/system-message";

export function ProjectBackground({
  project,
  openSession,
}: {
  project: ProjectSummary;
  openSession(sessionId: string): void;
}) {
  const t = useT();
  const access = useProjectsAccess();
  const activity = useQuery({
    queryKey: ["project-background", project.id],
    queryFn: ({ signal }) => access.background.get(project.id, signal),
    refetchInterval: 5_000,
  });
  const [draft, edit] = useState<ProjectBackgroundPolicy>();
  const [recover, setRecover] = useState<MutationPromise<ProjectBackgroundPolicy>>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const data = activity.data;
  async function settle(command: MutationPromise<ProjectBackgroundPolicy>) {
    setPending(true);
    setError("");
    try {
      await command;
      setRecover(undefined);
      edit(undefined);
      await activity.refetch();
    } catch (cause) {
      setError(rpcErrorText(cause) ?? t("projects.error.save"));
      setRecover(mutationSettlementIsUnknown(cause) ? command : undefined);
    } finally {
      setPending(false);
    }
  }

  return (
    <PanelSection title={t("projects.background.title")}>
      {activity.error && (
        <SystemMessage variant="error">
          {rpcErrorText(activity.error) ?? t("projects.background.loadError")}
        </SystemMessage>
      )}
      {error && <SystemMessage variant="error">{error}</SystemMessage>}
      {data && (
        <>
          <Metadata>
            {t("projects.background.usage", {
              active: data.active,
              maxActive: data.policy.maxActive,
              daily: data.admitted,
              maxDaily: data.policy.maxDailyRuns,
            })}
          </Metadata>
          {data.policy.paused && <p>{t("projects.background.paused")}</p>}
          {draft ? (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void settle(
                  access.background.setPolicy({
                    projectId: project.id,
                    policy: draft,
                  }),
                );
              }}
            >
              <Checkbox
                checked={draft.paused}
                onCheckedChange={(paused) => edit({ ...draft, paused })}
                disabled={pending || !!recover}
                label={t("projects.background.pause")}
              />
              <FormRow>
                <FormField label={t("projects.background.maxActive")}>
                  <TextField
                    type="number"
                    min={1}
                    max={32}
                    required
                    value={draft.maxActive}
                    onChange={(event) => edit({ ...draft, maxActive: Number(event.target.value) })}
                    disabled={pending || !!recover}
                  />
                </FormField>
                <FormField label={t("projects.background.maxDaily")}>
                  <TextField
                    type="number"
                    min={1}
                    max={1000}
                    required
                    value={draft.maxDailyRuns}
                    onChange={(event) =>
                      edit({ ...draft, maxDailyRuns: Number(event.target.value) })
                    }
                    disabled={pending || !!recover}
                  />
                </FormField>
              </FormRow>
              <FormActions label={t("projects.background.settings")}>
                {recover ? (
                  <Button
                    type="button"
                    pending={pending}
                    onClick={() => void settle(recover.retry())}
                  >
                    {t("common.retry")}
                  </Button>
                ) : (
                  <>
                    <Button type="button" onClick={() => edit(undefined)} disabled={pending}>
                      {t("common.cancel")}
                    </Button>
                    <Button type="submit" pending={pending}>
                      {t("projects.home.save")}
                    </Button>
                  </>
                )}
              </FormActions>
            </form>
          ) : (
            <Button size="sm" onClick={() => edit(data.policy)}>
              {t("projects.background.settings")}
            </Button>
          )}
          <Metadata>{t("projects.background.projectId", { id: project.id })}</Metadata>
          {data.recent.length > 0 && (
            <ul>
              {data.recent.map((entry) => (
                <li key={entry.runId}>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={entry.status === "retired"}
                    onClick={() => openSession(entry.sessionId)}
                  >
                    {entry.source.title}
                  </Button>
                  <Metadata>
                    {entry.source.name} · {entry.source.version} · {entry.outcome || entry.status}
                  </Metadata>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </PanelSection>
  );
}
