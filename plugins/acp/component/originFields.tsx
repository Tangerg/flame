import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import {
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { FormField, Select, SuggestField, vocab } from "@flame/ui";
import type { Agent } from "./operations";

/** The agent that works, and the folder it works in. */
export interface Origin {
  /** Absent for the one that is used unless another is chosen. */
  agentId?: string;
  cwd: string;
}

export function OriginFields({
  context,
  agents,
  value: { agentId, cwd },
  onChange,
  folder,
  error,
  disabled,
  t,
}: {
  context: WorkbenchContext;
  agents: readonly Agent[];
  value: Origin;
  onChange(value: Origin): void;
  folder?: Ref<HTMLInputElement>;
  /** What is wrong with the folder. */
  error: string | undefined;
  disabled: boolean;
  t: Translate;
}) {
  const known = useRuntimeSnapshot(context, [], async (signal) => {
    const folders = await context.runtime.workspaces
      .list({}, signal)
      .autoPagingToArray();
    // A task's folder goes away with the task.
    return folders.flatMap(({ kind, state, root }) =>
      kind === "local" && state === "ready" && root.hostPath
        ? [root.hostPath]
        : [],
    );
  });
  return (
    <>
      {agents.length > 1 && (
        <FormField label={t("agent")}>
          <Select
            value={agentId ?? null}
            options={agents.map(({ id, name }) => ({ value: id, label: name }))}
            disabled={disabled}
            onValueChange={(agentId) => onChange({ agentId, cwd })}
          />
        </FormField>
      )}
      <FormField label={t("folder")} error={error}>
        <SuggestField
          ref={folder}
          value={cwd}
          suggestions={[...new Set(known.value)].map((path) => ({
            value: path,
          }))}
          placeholder={t("folder.placeholder")}
          disabled={disabled}
          onValueChange={(cwd) => onChange({ agentId, cwd })}
          {...stylex.props(vocab.mono)}
        />
      </FormField>
    </>
  );
}
