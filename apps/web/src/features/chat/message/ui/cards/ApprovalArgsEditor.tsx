import * as stylex from "@stylexjs/stylex";
import { useId, useLayoutEffect, type RefObject } from "react";
import { type useApprovalArgsEditor } from "@/features/chat/message/application/approvalArgsEditor";
import { useT } from "@/lib/i18n/index";
import { TextButton } from "@/ui/index";
import { TextArea, vocab } from "@flame/ui";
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
  head: { justifyContent: "space-between", marginBlockEnd: space.s2 },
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
  const fieldId = useId();
  const errorId = useId();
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
  return (
    <div>
      <div
        {...(inline
          ? { className: "sr-only" }
          : stylex.props(vocab.line, styles.head, typeStep.uiMd, vocab.muted))}
      >
        <label htmlFor={fieldId}>{t(fieldLabels[draft.kind])}</label>
        {editAll && (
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
        )}
      </div>
      <TextArea
        fullWidth
        ref={field}
        id={fieldId}
        value={draft.text}
        aria-describedby={feedback ? errorId : undefined}
        rows={Math.min(12, draft.text.split("\n").length)}
        onChange={(event) => setText(event.target.value)}
        aria-invalid={feedback ? true : undefined}
        spellCheck={false}
        autoCorrect="off"
        autoCapitalize="none"
        {...stylex.props(
          vocab.mono,
          vocab.autosize,
          typeStep.code,
          styles.field,
          draft.kind === "command" && styles.command,
        )}
        readOnly={disabled}
      />
      {feedback && (
        <div
          id={errorId}
          role="alert"
          {...stylex.props(vocab.afterLine, vocab.danger, typeStep.uiSm)}
        >
          {feedback}
        </div>
      )}
    </div>
  );
}
