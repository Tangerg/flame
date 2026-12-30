import * as stylex from "@stylexjs/stylex";
import { Fragment, useRef, type RefObject } from "react";
import { runtimeFailure } from "@flame/runtime-client";
import type { RememberChoice } from "@flame/runtime-client/wire";
import {
  Button,
  ButtonGroup,
  Dropdown,
  Header,
  LiteralBlock,
  LiteralChange,
  Notice,
  PatchPreview,
  RequestCard,
  ShortcutKeys,
  vocab,
} from "@flame/ui";
import { reviewFileName } from "@/features/agent/public/messagePresentation";
import { changeLabels, useToolPathRoot } from "@/features/chat/public/tools/rendering";
import { useComposer } from "@/features/composer/public/composer";
import { useToolSource } from "@/features/plugins/public/tools";
import { useT } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import { retainDraftFocus } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { useStepResize } from "@/ui/atoms/use-step-resize";
import { space } from "@flame/ui/tokens.stylex";
import { useApprovalForm } from "../../application/approvalForm";
import {
  readCoverage,
  readProposal,
  readRisk,
  readRule,
  type ProposalReading,
} from "../../application/proposalReading";
import { ApprovalArgsEditor } from "./ApprovalArgsEditor";
import type { RequestFormProps } from "./requestFormProps";
import { requestStyles } from "./requestStyles";
import { useApprovalKeys } from "./useApprovalKeys";

const styles = stylex.create({
  subject: { display: "flex", flexDirection: "column", gap: space.s2 },
});

const LEAVE = {
  read: "approval.action.deny",
  edit: "common.cancel",
  review: "approval.preview.back",
} as const;

const SCOPES = {
  session: { label: "approval.action.allowSession", icon: "chat" },
  workspace: { label: "approval.action.allowWorkspace", icon: "folder" },
  global: { label: "approval.action.allowGlobal", icon: "globe" },
} as const;

/** A step of the Run that needs a decision before it starts. */
export function ApprovalForm({ request, asker, note, handle }: RequestFormProps<"approval">) {
  const t = useT();
  const form = useApprovalForm(request);
  const { step, review, editor, failure, isHeld, isCritical } = form;
  const root = useToolPathRoot();
  const proposal = review?.proposal ?? request.options.proposal;
  const reading = readProposal(t, proposal, root);
  const origin = useToolSource()(proposal.tool);
  const risk = readRisk(t, proposal.risk);
  const hasDraft = useComposer().useHasInput();
  const card = useRef<HTMLElement>(null);
  useApprovalKeys(card, form.pressKey);

  const rule = review?.rule;
  const said = [asker, ...(rule ? readRule(t, rule, root) : [origin, ...reading.details])];
  if (risk.length > 0) {
    said.push(<span {...stylex.props(isCritical && vocab.danger)}>{risk.join(" · ")}</span>);
  }
  const parts = said.filter(Boolean);
  const failureCode = failure && runtimeFailure(failure.error)?.code;
  const failureText = failure && (rpcErrorText(failure.error) ?? t("approval.preview.failed"));
  const isWrongEdit =
    step === "edit" && (failureCode === "edit_forbidden" || failureCode === "invalid_params");
  const problem = review?.conflicts.length
    ? t("rpcError.rule_conflict")
    : isWrongEdit
      ? undefined
      : failureText;

  return (
    <RequestCard
      ref={card}
      handle={handle}
      question={
        rule ? t("approval.ask.action", { action: t(SCOPES[rule.scope].label) }) : reading.question
      }
      note={note}
      description={
        parts.length > 0 &&
        parts.map((part, index) => (
          <Fragment key={index}>
            {index > 0 && " · "}
            {part}
          </Fragment>
        ))
      }
      onEscape={() => form.pressKey("escape")}
      pendingLabel={form.isPending ? t("common.loading") : undefined}
      start={
        step === "read" && editor.editable ? (
          <Button variant="ghost" size="sm" disabled={isHeld} onClick={editor.edit}>
            <Icon name="edit" size="sm" />
            {t("approval.action.edit")}
          </Button>
        ) : (
          step === "edit" &&
          editor.editAll && (
            <Button variant="ghost" size="sm" disabled={isHeld} onClick={editor.editAll}>
              {t("approval.args.editAll")}
            </Button>
          )
        )
      }
      answers={
        <>
          <RequestCard.Action
            variant="outline"
            disabled={!form.canLeave}
            focusableWhenDisabled
            onMouseDown={retainDraftFocus}
            onClick={form.leave}
          >
            {t(LEAVE[step])}
            <ShortcutKeys compact combo="Escape" />
          </RequestCard.Action>
          {step === "review" ? (
            <RequestCard.Action
              variant={isCritical ? "danger" : "primary"}
              disabled={isHeld || !!review?.conflicts.length}
              onClick={form.confirm}
            >
              {t(rule ? "approval.preview.confirm" : "approval.action.allowOnce")}
            </RequestCard.Action>
          ) : (
            <Allow
              card={card}
              remember={request.options.remember}
              isCritical={isCritical}
              isHeld={isHeld}
              showsKey={form.allowsByKey && !hasDraft}
              onAllow={form.allow}
            />
          )}
        </>
      }
    >
      <div ref={useStepResize(step)} {...stylex.props(styles.subject)}>
        {step !== "edit" ? (
          <Subject reading={reading} />
        ) : (
          editor.replaced && (
            <Subject reading={readProposal(t, { ...proposal, arguments: editor.replaced }, root)} />
          )
        )}
        {step === "edit" && (
          <ApprovalArgsEditor
            editor={editor}
            disabled={isHeld}
            error={isWrongEdit ? failureText : undefined}
          />
        )}
        {problem && <Notice status="danger">{problem}</Notice>}
      </div>
    </RequestCard>
  );
}

function Allow({
  card,
  remember,
  isCritical,
  isHeld,
  showsKey,
  onAllow,
}: {
  card: RefObject<HTMLElement | null>;
  remember: readonly RememberChoice[];
  isCritical: boolean;
  isHeld: boolean;
  showsKey: boolean;
  onAllow(remember?: RememberChoice): void;
}) {
  const t = useT();
  const trigger = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const variant = isCritical ? "danger" : "primary";
  const once = (
    <RequestCard.Action
      variant={variant}
      disabled={isHeld}
      focusableWhenDisabled
      onMouseDown={retainDraftFocus}
      onClick={() => onAllow()}
    >
      {t("approval.action.allowOnce")}
      {showsKey && <ShortcutKeys compact combo="Enter" />}
    </RequestCard.Action>
  );
  const [choice] = remember;
  if (!choice) return once;

  function returnFocus() {
    const heir = trigger.current ?? card.current;
    const active = heir?.ownerDocument.activeElement;
    // The answer may have moved the focus on before the menu has closed.
    return active === heir?.ownerDocument.body || menu.current?.contains(active ?? null)
      ? heir
      : false;
  }
  return (
    <Dropdown>
      {() => (
        <>
          <ButtonGroup aria-label={t("approval.action.allowOptions")}>
            {once}
            <Button
              ref={trigger}
              render={<Dropdown.Trigger />}
              focusableWhenDisabled
              aria-label={t("approval.action.allowOptions")}
              variant={variant}
              size="sm"
              isIconOnly
              disabled={isHeld}
            >
              <ButtonGroup.Separator />
              <Icon name="chevron-down" size="xs" />
            </Button>
          </ButtonGroup>
          <Dropdown.Popover ref={menu} placement="top end" finalFocus={returnFocus}>
            <Dropdown.Menu>
              <Dropdown.Section>
                <Header>{readCoverage(t, choice.subject)}</Header>
                {remember.map((choice) => (
                  <Dropdown.Item key={choice.id} onClick={() => onAllow(choice)}>
                    <Icon name={SCOPES[choice.scope].icon} />
                    {t(SCOPES[choice.scope].label)}
                  </Dropdown.Item>
                ))}
              </Dropdown.Section>
            </Dropdown.Menu>
          </Dropdown.Popover>
        </>
      )}
    </Dropdown>
  );
}

/** What the decision is about, whole and as it would run. */
function Subject({ reading }: { reading: ProposalReading }) {
  const t = useT();
  const root = useToolPathRoot();
  const { command, script, files, patch, replaced, others } = reading;
  const changes =
    files.length > 0 ? (
      <PatchPreview
        omitSingleHeading
        files={files.map((change) => ({ ...change, ...reviewFileName(t, change, root) }))}
      />
    ) : patch ? (
      <LiteralBlock diff label={t("approval.args.patch")} text={patch} />
    ) : (
      replaced && (
        <LiteralChange
          labels={changeLabels(t)}
          original={replaced.before}
          revised={replaced.after}
        />
      )
    );
  return (
    <>
      {command && <LiteralBlock label={t("approval.args.command")} text={command} />}
      {script && <LiteralBlock label={t("approval.args.script")} text={script} />}
      {changes && <div {...stylex.props(requestStyles.block)}>{changes}</div>}
      {others && <LiteralBlock label={t("approval.args.label")} text={others} />}
    </>
  );
}
