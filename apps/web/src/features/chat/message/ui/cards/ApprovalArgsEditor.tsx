import { useLayoutEffect, useRef } from "react";
import type { useApprovalArgsEditor } from "@/features/chat/message/application/approvalArgsEditor";
import { useT } from "@/lib/i18n/index";
import { CodeField } from "@flame/ui";
import { requestStyles } from "./requestStyles";

const LABEL = {
  command: "approval.args.command",
  patch: "approval.args.patch",
  new_string: "approval.edit.after",
  json: "approval.args.label",
} as const;

const INVALID = {
  command: "approval.args.emptyCommand",
  patch: "approval.args.emptyPatch",
  new_string: "approval.args.invalid",
  json: "approval.args.invalid",
} as const;

export function ApprovalArgsEditor({
  editor: { draft, invalid, setText },
  disabled,
  error,
}: {
  editor: ReturnType<typeof useApprovalArgsEditor>;
  disabled: boolean;
  error?: string;
}) {
  const t = useT();
  const field = useRef<HTMLTextAreaElement>(null);
  const feedback = invalid && draft ? t(INVALID[draft.kind]) : error;
  useLayoutEffect(() => {
    const input = field.current;
    // What a command of one line lacks is mostly at its end.
    if (draft?.kind !== "command" || !input || input.value.includes("\n")) return;
    input.setSelectionRange(input.value.length, input.value.length);
  }, [draft?.kind]);
  useLayoutEffect(() => {
    const input = field.current;
    if (!input) return;
    const active = input.ownerDocument.activeElement;
    // A failure that arrives later leaves the reader where they have gone since.
    const isElsewhere =
      active !== input.ownerDocument.body && !input.closest("section")?.contains(active);
    if (!feedback || !isElsewhere) input.focus({ preventScroll: true });
  }, [draft?.kind, feedback]);
  if (!draft) return null;
  return (
    <CodeField
      ref={field}
      aria-label={t(LABEL[draft.kind])}
      error={feedback}
      rows="fit"
      value={draft.text}
      onValueChange={setText}
      readOnly={disabled}
      styles={requestStyles.field}
    />
  );
}
