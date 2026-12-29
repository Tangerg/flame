import * as stylex from "@stylexjs/stylex";
import { useId, useLayoutEffect, useRef } from "react";
import { motion } from "motion/react";
import { runtimeFailure } from "@flame/runtime-client";
import type { ApprovalPreview } from "@flame/runtime-client/wire";
import { approvalSubjectValue } from "@/features/agent/public/approvalPolicy";
import { type ApprovalRequest } from "@/features/agent/public/hitl";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { Icon, Surface } from "@/ui/index";
import { iconGlyph } from "@/ui/icons/index";
import { retainDraftFocus } from "@/ui/agent/index";
import { APPROVAL_ITEMS } from "@/ui/agent/transcript-source";
import { Button, DecisionBar, MenuActions, SplitButton, isImeKey, Notice, vocab } from "@flame/ui";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useApprovalCardActions } from "../../application/approvalCardActions";
import { ApprovalArgsEditor } from "./ApprovalArgsEditor";
import { ApprovalProposal } from "./ApprovalProposal";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { messageStyles as ms } from "../messageStyles";

const styles = stylex.create({
  decisions: { paddingInline: space.s4, paddingBlock: `${space.s2} ${space.s4}` },
  summary: { flexWrap: "wrap", overflowWrap: "anywhere", rowGap: space.s1 },
  conflict: { paddingInline: space.s4, paddingBottom: space.s2 },
});

const scopes = {
  session: { label: "approval.action.allowSession", icon: "chat" },
  workspace: { label: "approval.action.allowWorkspace", icon: "folder" },
  global: { label: "approval.action.allowGlobal", icon: "globe" },
} as const;

const edits = {
  command: "approval.args.editCommand",
  patch: "approval.args.editPatch",
  new_string: "approval.args.editReplacement",
  json: "approval.args.edit",
} as const;

function ApprovalScope({ review, id }: { review: ApprovalPreview; id: string }) {
  const t = useT();
  const { disclosureTransition } = useMotion();
  const { rule, proposal } = review;
  const subject = rule?.subject;
  const scope = rule && scopes[rule.scope];
  const details: string[] = [];
  if (subject) {
    if (subject.kind === "all") details.push(t("approval.preview.all"));
    else {
      const value = approvalSubjectValue(subject);
      details.push(
        subject.kind === "glob"
          ? t("approvals.subject.glob")
          : t(`approval.preview.${subject.field}`),
      );
      if (
        value &&
        subject.field !== "arguments" &&
        (subject.kind === "glob" || value !== proposal.targetLabel)
      )
        details.push(value);
      if (rule.scope === "global" && subject.workspaceId)
        details.push(t("approval.preview.folderOnly"));
    }
  }
  if (rule?.expiresAt) details.push(rule.expiresAt);
  return (
    <motion.div
      id={id}
      role="status"
      initial={{ opacity: 0, x: -4 }}
      animate={{ opacity: 1, x: 0 }}
      transition={disclosureTransition}
      {...stylex.props(vocab.line, vocab.fill, styles.summary, typeStep.uiSm)}
    >
      <span {...stylex.props(vocab.lineTight, vocab.strong)}>
        <Icon name={scope?.icon ?? "shield-check"} size="sm" />
        {t(scope?.label ?? "approval.action.allowOnce")}
      </span>
      {details.length > 0 && (
        <span {...stylex.props(vocab.muted, vocab.wrapText)}>{details.join(" · ")}</span>
      )}
    </motion.div>
  );
}

export function ApprovalCard({ request }: { request: ApprovalRequest }) {
  const { proposal, remember } = request.options;
  const t = useT();
  const titleId = useId();
  const descriptionId = useId();
  const scopeId = useId();
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const {
    disabled,
    allowDisabled,
    editor,
    failure,
    argsReadOnly,
    approve,
    decline,
    pending,
    review,
    confirm,
    back,
    staged,
  } = useApprovalCardActions(request, runtimeAvailable);
  const surface = useRef<HTMLDivElement>(null);
  const editButton = useRef<HTMLButtonElement>(null);
  const optionsButton = useRef<HTMLButtonElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  const backButton = useRef<HTMLButtonElement>(null);
  const reviewing = !!review;
  const editing = !!editor.draft;
  const conflict = !!review?.conflicts.length;
  const failureCode = failure && runtimeFailure(failure.error)?.code;
  const failureText = failure && (rpcErrorText(failure.error) ?? t("approval.preview.failed"));
  const argumentError =
    editing && (failureCode === "edit_forbidden" || failureCode === "invalid_params");
  const returning = useRef(false);

  useLayoutEffect(() => {
    if (returning.current) {
      returning.current = false;
      if (!editing) optionsButton.current?.focus({ preventScroll: true });
      return;
    }
    const card = surface.current;
    if (!reviewing || !card) return;
    const doc = card.ownerDocument;
    if (doc.activeElement === doc.body || card.contains(doc.activeElement)) {
      backButton.current?.focus({ preventScroll: true });
    }
  }, [reviewing, editing]);

  function goBack() {
    returning.current = true;
    back();
  }

  function cancelPreview() {
    back();
    (editing ? input : optionsButton).current?.focus({ preventScroll: true });
  }

  function cancelEdit() {
    editor.cancel();
    editButton.current?.focus({ preventScroll: true });
  }

  return (
    <Surface
      ref={surface}
      inset="none"
      role="group"
      aria-labelledby={titleId}
      aria-describedby={descriptionId}
      aria-busy={!!pending || undefined}
      tabIndex={-1}
      data-slot="approval-surface"
      {...{ [APPROVAL_ITEMS]: request.itemId }}
      data-reading-focus="group"
      data-chrome-focus=""
      onKeyDown={(event) => {
        if (
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          staged ||
          (!pending && !review && !editing) ||
          !event.currentTarget.contains(event.target as Node)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        if (pending) cancelPreview();
        else if (review) goBack();
        else cancelEdit();
      }}
      className={stylex.props(ms.cardClip).className}
    >
      <ApprovalProposal
        original={proposal}
        preview={review?.proposal}
        editing={editor.draft?.kind}
        titleId={titleId}
        descriptionId={descriptionId}
      >
        {editing && (
          <ApprovalArgsEditor
            field={input}
            editor={editor}
            disabled={argsReadOnly}
            error={argumentError ? failureText : undefined}
          />
        )}
      </ApprovalProposal>
      {(conflict || (failureText && !argumentError)) && (
        <div {...stylex.props(styles.conflict)}>
          <Notice status="danger">{conflict ? t("rpcError.rule_conflict") : failureText}</Notice>
        </div>
      )}
      <DecisionBar
        {...stylex.props(styles.decisions)}
        leading={
          review ? (
            <ApprovalScope id={scopeId} review={review} />
          ) : (
            (editor.editable || pending) && (
              <Button
                ref={editButton}
                variant="ghost"
                size="sm"
                disabled={staged}
                onClick={pending ? cancelPreview : editing ? cancelEdit : editor.edit}
                {...stylex.props(vocab.muted)}
              >
                <Icon name={editing || pending ? "x" : "edit"} size="sm" />
                {t(
                  pending
                    ? "common.cancel"
                    : editing
                      ? "approval.args.cancel"
                      : edits[editor.primary],
                )}
              </Button>
            )
          )
        }
      >
        {review ? (
          <>
            <DecisionBar.Action
              ref={backButton}
              variant="outline"
              disabled={staged}
              onClick={goBack}
              aria-describedby={scopeId}
            >
              {t("approval.preview.back")}
            </DecisionBar.Action>
            <DecisionBar.Action
              variant="primary"
              disabled={disabled || conflict}
              onClick={confirm}
              aria-describedby={scopeId}
            >
              {t("approval.preview.confirm")}
            </DecisionBar.Action>
          </>
        ) : (
          <>
            <DecisionBar.Action
              variant="outline"
              disabled={disabled}
              focusableWhenDisabled
              onMouseDown={retainDraftFocus}
              onClick={decline}
            >
              {t("approval.action.deny")}
            </DecisionBar.Action>
            <SplitButton
              variant="primary"
              size="sm"
              disabled={allowDisabled}
              pending={pending && (pending === "edit" ? "primary" : "menu")}
              focusableWhenDisabled
              onMouseDown={editing ? undefined : retainDraftFocus}
              onClick={() => approve()}
              menuRef={optionsButton}
              menuLabel={t("approval.action.allowOptions")}
              menu={
                remember.length > 0 && (
                  <MenuActions
                    items={remember.map((choice) => ({
                      id: choice.id,
                      icon: iconGlyph(scopes[choice.scope].icon),
                      label: t(scopes[choice.scope].label),
                      onClick: () => approve(choice.id),
                    }))}
                  />
                )
              }
            >
              {t(editing ? "approval.args.review" : "approval.action.allowOnce")}
            </SplitButton>
          </>
        )}
      </DecisionBar>
    </Surface>
  );
}
