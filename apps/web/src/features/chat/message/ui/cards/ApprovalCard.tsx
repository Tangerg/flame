import * as stylex from "@stylexjs/stylex";
import { useId, useLayoutEffect, useRef } from "react";
import { motion } from "motion/react";
import { runtimeFailure } from "@flame/runtime-client";
import type { ApprovalPreview } from "@flame/runtime-client/wire";
import { describeApprovalSubject } from "@/features/agent/public/approvalPolicy";
import { type ApprovalRequest } from "@/features/agent/public/hitl";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { Icon, Surface } from "@/ui/index";
import { retainDraftFocus } from "@/ui/agent/index";
import { Button, ButtonGroup, Dropdown, isImeKey, vocab } from "@flame/ui";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useApprovalCardActions } from "../../application/approvalCardActions";
import { ApprovalArgsEditor } from "./ApprovalArgsEditor";
import { ApprovalProposal } from "./ApprovalProposal";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { messageStyles as ms } from "../messageStyles";

const styles = stylex.create({
  start: { marginInlineEnd: "auto" },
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
      const match = describeApprovalSubject(subject, t);
      details.push(
        subject.kind === "glob"
          ? t("approvals.subject.glob")
          : t(`approval.preview.${subject.field}`),
      );
      if (
        match &&
        subject.field !== "arguments" &&
        (subject.kind === "glob" || match.value !== proposal.targetLabel)
      )
        details.push(match.value);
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
  const { proposal, allowed, remember } = request.options;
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
  const optionsMenu = useRef<HTMLDivElement>(null);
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

  function restoreOptionsFocus() {
    // A fast preview replaces the trigger before the menu finishes closing.
    // Let the review take focus instead of falling back to the composer.
    const trigger = optionsButton.current;
    if (!trigger) return false;
    const doc = trigger.ownerDocument;
    return doc.activeElement === doc.body || optionsMenu.current?.contains(doc.activeElement)
      ? trigger
      : false;
  }

  const allow = (
    <Button
      variant="primary"
      size="sm"
      disabled={allowDisabled}
      isPending={pending === "edit"}
      focusableWhenDisabled
      onMouseDown={editing ? undefined : retainDraftFocus}
      onClick={() => approve()}
    >
      {t(editing ? "approval.args.review" : "approval.action.allowOnce")}
    </Button>
  );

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
        prompt={request.prompt}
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
        <p role="alert" {...stylex.props(styles.conflict, vocab.danger, typeStep.uiSm)}>
          {conflict ? t("rpcError.rule_conflict") : failureText}
        </p>
      )}
      <div {...stylex.props(ms.cardActions)}>
        {review ? (
          <>
            <ApprovalScope id={scopeId} review={review} />
            <Button
              ref={backButton}
              variant="outline"
              size="sm"
              disabled={staged}
              onClick={goBack}
              aria-describedby={scopeId}
            >
              {t("approval.preview.back")}
            </Button>
            <Button
              variant="primary"
              size="sm"
              disabled={disabled || conflict}
              onClick={confirm}
              aria-describedby={scopeId}
            >
              {t("approval.preview.confirm")}
            </Button>
          </>
        ) : (
          <>
            {(editor.editable || pending) && (
              <Button
                ref={editButton}
                variant="ghost"
                size="sm"
                disabled={staged}
                onClick={pending ? cancelPreview : editing ? cancelEdit : editor.edit}
                {...stylex.props(styles.start, vocab.muted)}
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
            )}
            {allowed.includes("deny") && (
              <Button
                variant="outline"
                size="sm"
                disabled={disabled}
                focusableWhenDisabled
                onMouseDown={retainDraftFocus}
                onClick={decline}
              >
                {t("approval.action.deny")}
              </Button>
            )}
            {allowed.includes("allow") &&
              (remember.length === 0 ? (
                allow
              ) : (
                <Dropdown>
                  {() => (
                    <>
                      <ButtonGroup aria-label={t("approval.action.allowOptions")}>
                        {allow}
                        <Button
                          ref={optionsButton}
                          render={<Dropdown.Trigger />}
                          focusableWhenDisabled
                          aria-label={t("approval.action.allowOptions")}
                          variant="primary"
                          size="sm"
                          isIconOnly
                          disabled={allowDisabled}
                          isPending={pending === "rule"}
                        >
                          <ButtonGroup.Separator />
                          <Icon name="chevron-down" size="xs" />
                        </Button>
                      </ButtonGroup>
                      <Dropdown.Popover
                        ref={optionsMenu}
                        placement="bottom end"
                        finalFocus={restoreOptionsFocus}
                      >
                        <Dropdown.Menu>
                          {remember.map((choice) => (
                            <Dropdown.Item key={choice.id} onClick={() => approve(choice.id)}>
                              <Icon name={scopes[choice.scope].icon} />
                              {t(scopes[choice.scope].label)}
                            </Dropdown.Item>
                          ))}
                        </Dropdown.Menu>
                      </Dropdown.Popover>
                    </>
                  )}
                </Dropdown>
              ))}
          </>
        )}
      </div>
    </Surface>
  );
}
