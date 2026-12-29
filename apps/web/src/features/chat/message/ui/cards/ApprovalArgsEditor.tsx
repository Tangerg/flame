import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, type RefObject } from "react";
import type { useApprovalArgsEditor } from "@/features/chat/message/application/approvalArgsEditor";
import { useT } from "@/lib/i18n/index";
import { TextButton } from "@/ui/index";
import { CodeField } from "@flame/ui";
import { weight } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  command: { fontWeight: weight.medium },
});

const fieldLabels = {
  command: "approval.args.command",
  patch: "approval.args.patch",
  new_string: "approval.edit.after",
  json: "approval.args.label",
} as const;

export function ApprovalArgsEditor({
  field,
  editor,
  disabled,
  error,
}: {
  field: RefObject<HTMLTextAreaElement | null>;
  editor: ReturnType<typeof useApprovalArgsEditor>;
  disabled: boolean;
  error?: string;
}) {
  const t = useT();
  const { draft, invalid, editAll, setText } = editor;
  const feedback = invalid
    ? t(
        draft?.kind === "command"
          ? "approval.args.emptyCommand"
          : draft?.kind === "patch"
            ? "approval.args.emptyPatch"
            : "approval.args.invalid",
      )
    : error;
  useLayoutEffect(() => {
    const input = field.current;
    if (!input) return;
    const doc = input.ownerDocument;
    if (
      feedback &&
      doc.activeElement !== doc.body &&
      !input.closest('[data-slot="approval-surface"]')?.contains(doc.activeElement)
    ) {
      return;
    }
    input.focus({ preventScroll: true });
  }, [draft?.kind, feedback, field]);
  if (!draft) return null;

  const inline = !editAll && (draft.kind === "command" || draft.kind === "patch");
  const label = t(fieldLabels[draft.kind]);
  const action = editAll && (
    <TextButton
      type="button"
      shape="link"
      tone="accent"
      size="xs"
      disabled={disabled}
      onClick={editAll}
    >
      {t("approval.args.editAll")}
    </TextButton>
  );
  return (
    <CodeField
      ref={field}
      {...(inline ? { "aria-label": label } : { label, action })}
      error={feedback}
      rows="fit"
      value={draft.text}
      onValueChange={setText}
      readOnly={disabled}
      styles={draft.kind === "command" ? styles.command : undefined}
    />
  );
}
