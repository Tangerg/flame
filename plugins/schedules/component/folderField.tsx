import * as stylex from "@stylexjs/stylex";
import {
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { FormField, SuggestField, vocab } from "@flame/ui";

/** The folder a run works in: one that is known already, or any other path. */
export function FolderField({
  value,
  error,
  disabled,
  onChange,
  context,
  t,
}: {
  value: string;
  error: string | undefined;
  disabled: boolean;
  onChange(value: string): void;
  context: WorkbenchContext;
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
    <FormField label={t("field.folder")} error={error}>
      <SuggestField
        value={value}
        suggestions={[...new Set(known.value)].map((path) => ({ value: path }))}
        placeholder={t("field.folder.placeholder")}
        disabled={disabled}
        onValueChange={onChange}
        {...stylex.props(vocab.mono)}
      />
    </FormField>
  );
}
