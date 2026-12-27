import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, type RefObject } from "react";
import { type useApprovalArgsEditor } from "@/features/chat/message/application/approvalArgsEditor";
import { useT } from "@/lib/i18n/index";
import { TextButton } from "@/ui/index";
import { FormField, TextArea, vocab } from "@flame/ui";
import { leading, radius, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  field: {
    display: "block",
    minHeight: "1lh",
    maxHeight: "12lh",
    lineHeight: leading.relaxed,
    paddingBlock: space.s2_5,
    borderRadius: radius.sm,
  },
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
    )
      return;
    input.focus({ preventScroll: true });
  }, [draft?.kind, feedback, field]);
  if (!draft) return null;

  const inline = !editAll && (draft.kind === "command" || draft.kind === "patch");
  const label = t(fieldLabels[draft.kind]);
  const control = (
    <TextArea
      fullWidth
      ref={field}
      aria-label={inline ? label : undefined}
      value={draft.text}
      rows={Math.min(12, draft.text.split("\n").length)}
      onChange={(event) => setText(event.target.value)}
      spellCheck={false}
      autoCorrect="off"
      autoCapitalize="none"
      {...stylex.props(
        vocab.mono,
        typeStep.code,
        styles.field,
        draft.kind === "command" && styles.command,
      )}
      readOnly={disabled}
    />
  );
  if (inline) return <FormField error={feedback}>{control}</FormField>;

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
    <FormField label={label} action={action} error={feedback}>
      {control}
    </FormField>
  );
}
