import { useSyncExternalStore, type ReactNode } from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import { FormField, FormRow, Select, ListBox, Label } from "@flame/ui";
import type { MCPSettings } from "./settings";
import type { LaunchSelection } from "./import";
import { ReadStatus } from "./feedback";

interface Choice {
  value: string;
  label: string;
  disabled?: boolean;
}

function Picker({
  label,
  hint,
  value,
  choices,
  busy,
  onChange,
}: {
  label: string;
  hint?: ReactNode;
  value: string;
  choices: Choice[];
  busy: boolean;
  onChange: (key: string) => void;
}) {
  return (
    <FormField label={label} hint={hint}>
      <Select
        items={choices}
        value={value}
        disabled={busy}
        onValueChange={(next) => next !== null && onChange(next)}
      >
        <Select.Trigger aria-label={label}>
          <Select.Value />
          <Select.Indicator />
        </Select.Trigger>
        <Select.Popover>
          <ListBox>
            {choices.map((choice) => (
              <ListBox.Item
                key={choice.value}
                id={choice.value}
                textValue={choice.label}
                disabled={choice.disabled}
              >
                <Label>{choice.label}</Label>
                <ListBox.ItemIndicator />
              </ListBox.Item>
            ))}
          </ListBox>
        </Select.Popover>
      </Select>
    </FormField>
  );
}

export function LaunchPicker({
  context,
  settings,
  t,
  selection,
  busy,
  onChange,
}: {
  context: WorkbenchContext;
  settings: MCPSettings;
  t: Translate;
  selection: LaunchSelection;
  busy: boolean;
  onChange: (selection: LaunchSelection) => void;
}) {
  const { launch } = useSyncExternalStore(
    settings.subscribe,
    settings.getSnapshot,
  );
  const { programs, workspaces } = launch.data ?? {
    programs: [],
    workspaces: [],
  };
  const selected = programs.find(
    (p) =>
      p.id === selection.executable?.id &&
      p.version === selection.executable.version,
  );
  const available = programs.some((p) => p.enabled);
  const ready = workspaces.filter((workspace) => workspace.state === "ready");
  const root = ready.find((w) => w.id === selection.workspaceId);
  return (
    <>
      <ReadStatus
        read={launch}
        t={t}
        retry={() => settings.readLaunch(context)}
      />
      <FormRow>
        <Picker
          label={t("mcp.form.program")}
          hint={
            launch.phase === "ready" && !available && t("mcp.form.program.none")
          }
          choices={[
            {
              value: "unselected",
              label: t("mcp.form.program.choose"),
              disabled: true,
            },
            ...programs.map((program) => ({
              value: program.id,
              label: programs.some(
                (p) => p.id !== program.id && p.label === program.label,
              )
                ? `${program.label} · ${program.id.slice(-8)}`
                : program.label,
              disabled: !program.enabled,
            })),
          ]}
          value={selected?.id ?? "unselected"}
          busy={busy || !available || launch.phase !== "ready"}
          onChange={(id) => {
            const executable = programs.find((p) => p.id === id && p.enabled);
            if (executable) onChange({ ...selection, executable });
          }}
        />
        <Picker
          label={t("mcp.form.workspace")}
          choices={[
            { value: "unset", label: t("mcp.form.workspace.default") },
            ...ready.map((w) => ({
              value: w.id,
              label: w.root.hostPath ?? w.root.label,
            })),
            ...(!root && selection.workspaceId
              ? [
                  {
                    value: selection.workspaceId,
                    label: selection.workspaceId,
                    disabled: true,
                  },
                ]
              : []),
          ]}
          value={selection.workspaceId || "unset"}
          busy={busy || launch.phase !== "ready"}
          onChange={(id) =>
            onChange({
              ...selection,
              workspaceId: id === "unset" ? undefined : id,
            })
          }
        />
      </FormRow>
    </>
  );
}
