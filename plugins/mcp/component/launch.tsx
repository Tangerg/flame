import { useEffect, useEffectEvent, useSyncExternalStore } from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import { FormField, FormRow, Select } from "@flame/ui";
import type { MCPSettings } from "./settings";
import type { LaunchSelection } from "./import";
import { ReadFailure } from "./feedback";

const NO_FOLDER = "";

/** The program the Runtime may start, and the folder it starts in. */
export function LaunchPicker({
  context,
  settings,
  t,
  selection,
  error,
  disabled,
  onChange,
}: {
  context: WorkbenchContext;
  settings: MCPSettings;
  t: Translate;
  selection: LaunchSelection;
  error?: string | false;
  disabled: boolean;
  onChange(selection: LaunchSelection): void;
}) {
  const { launch } = useSyncExternalStore(
    settings.subscribe,
    settings.getSnapshot,
  );
  const load = useEffectEvent(() => settings.readLaunch(context));
  useEffect(() => load(), [settings, context.signal]);
  const { executable, workspaceId = NO_FOLDER } = selection;
  const programs = launch.data?.programs ?? [];
  const folders = (launch.data?.workspaces ?? [])
    .filter(({ state }) => state === "ready")
    .map(({ id, root }) => ({ value: id, label: root.hostPath ?? root.label }));
  const isListed = folders.some(({ value }) => value === workspaceId);
  const none =
    launch.data &&
    !programs.some(({ enabled }) => enabled) &&
    t("mcp.form.executable.none");
  return (
    <>
      <ReadFailure
        read={launch}
        t={t}
        retry={() => settings.readLaunch(context)}
      />
      <FormRow>
        <FormField
          label={t("mcp.form.executable")}
          error={error && (none || error)}
          hint={none || undefined}
        >
          <Select
            disabled={disabled || !programs.some(({ enabled }) => enabled)}
            placeholder={t("mcp.form.executable.choose")}
            value={
              programs.find(
                ({ id, version }) =>
                  id === executable?.id && version === executable.version,
              )?.id ?? null
            }
            onValueChange={(id) =>
              onChange({
                ...selection,
                executable: programs.find((program) => program.id === id),
              })
            }
            options={programs.map(({ id, label, enabled }) => ({
              value: id,
              label,
              description: programs.some(
                (other) => other.id !== id && other.label === label,
              )
                ? id
                : undefined,
              disabled: !enabled,
            }))}
          />
        </FormField>
        <FormField label={t("mcp.form.workspace")}>
          <Select
            disabled={disabled || !launch.data}
            value={workspaceId}
            onValueChange={(id) =>
              onChange({ ...selection, workspaceId: id || undefined })
            }
            search={{
              label: t("common.search"),
              empty: t("common.noMatches"),
            }}
            options={[
              { value: NO_FOLDER, label: t("mcp.form.workspace.default") },
              ...folders,
              // The one it was saved with is no longer available.
              ...(workspaceId && !isListed
                ? [{ value: workspaceId, label: workspaceId, disabled: true }]
                : []),
            ]}
          />
        </FormField>
      </FormRow>
    </>
  );
}
