import type { Ref } from "react";
import {
  useLocalFolderPaths,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { FolderField, FormField, Select } from "@flame/ui";
import type { Agent } from "./operations";

/** The agent that works, and the folder it works in. */
export interface Origin {
  agentId?: string;
  cwd: string;
}

export function OriginFields({
  context,
  agents,
  value: { agentId, cwd },
  onChange,
  picker,
  folder,
  error,
  disabled,
  t,
}: {
  context: WorkbenchContext;
  agents: readonly Agent[];
  value: Origin;
  onChange(value: Origin): void;
  picker?: Ref<HTMLButtonElement>;
  folder?: Ref<HTMLInputElement>;
  /** What is wrong with the folder. */
  error: string | undefined;
  disabled: boolean;
  t: Translate;
}) {
  const folders = useLocalFolderPaths(context);
  const missing =
    agentId !== undefined &&
    agents.length > 0 &&
    !agents.some(({ id }) => id === agentId);
  return (
    <>
      {(agents.length > 1 || missing || !agentId) && (
        <FormField
          label={t("agent")}
          error={missing ? t("agent.missing", { agent: agentId }) : undefined}
        >
          <Select
            ref={picker}
            value={missing ? null : (agentId ?? null)}
            placeholder={t("agent.choose")}
            options={agents.map(({ id, name }) => ({ value: id, label: name }))}
            disabled={disabled || !agents.length}
            onValueChange={(agentId) => onChange({ agentId, cwd })}
          />
        </FormField>
      )}
      <FolderField
        ref={folder}
        label={t("folder")}
        error={error}
        value={cwd}
        paths={folders.value}
        placeholder={t("folder.placeholder")}
        disabled={disabled}
        onValueChange={(cwd) => onChange({ agentId, cwd })}
      />
    </>
  );
}
