import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { prettyJSON, isJSONObject } from "@frame/sdk/json";
import { approvalHeadline, builtinToolName } from "@/features/agent/public/messagePresentation";
import { toolIconFor } from "@/features/agent/public/toolIcon";
import { type ApprovalRequest } from "@/features/agent/public/hitl";
import { BUILTIN_TOOLS } from "@/foundation/protocolValues.generated";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useT } from "@/lib/i18n/index";
import { Icon, Surface, Well } from "@/ui/index";
import { retainDraftFocus } from "@/ui/agent/index";
import { Button, Disclosure, Dropdown, toneInk, vocab } from "@flame/ui";
import { useApprovalArgsEditor } from "@/features/chat/message/application/approvalArgsEditor";
import { useApprovalCardActions } from "@/features/chat/message/application/approvalCardActions";
import { ApprovalArgsEditor } from "@/features/chat/message/ui/cards/ApprovalArgsEditor";
import { shellApprovalPreview } from "@/features/chat/message/ui/cards/shellApprovalPreview";
import { face, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { messageStyles as ms } from "@/features/chat/message/ui/messageStyles";
const ac = stylex.create({
  title: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    columnGap: space.s3,
    rowGap: space.s1,
  },
  target: { display: "block", marginBlockStart: space.s1_5, overflowWrap: "anywhere" },
  reason: { overflowWrap: "anywhere" },
  separate: { flexBasis: "100%" },
  shellTiming: { display: "flex", flexWrap: "wrap", columnGap: space.s4, rowGap: space.s1 },
  editPreview: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr)",
    margin: 0,
    alignItems: "baseline",
    columnGap: space.s3,
    rowGap: space.s1_5,
  },
  editText: { margin: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

export function ApprovalCard({ request }: { request: ApprovalRequest }) {
  const { proposal, allowed, editablePaths, remember } = request.options;
  const source = proposal.tool;
  const tool = {
    name: source.name,
    source,
    ...(source.origin === "builtin" ? BUILTIN_TOOLS[source.name] : {}),
  };
  const risk = proposal.risk;
  const t = useT();
  const promptId = useId();
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const descriptionId = useId();
  const builtin = builtinToolName(tool);
  const args = isJSONObject(proposal.arguments) ? proposal.arguments : {};
  const keys = Object.keys(args);
  const path =
    (tool.category === "edit" || tool.category === "read") &&
    typeof args.path === "string" &&
    args.path
      ? args.path
      : undefined;
  const command =
    builtin === "shell" && typeof args.command === "string" && args.command.trim()
      ? args.command
      : undefined;
  const shellPreview = command ? shellApprovalPreview(t, args) : undefined;
  const patch =
    builtin === "apply_patch" && typeof args.patch === "string" && args.patch
      ? args.patch
      : undefined;
  const replacement =
    builtin === "edit" &&
    path &&
    typeof args.old_string === "string" &&
    args.old_string &&
    typeof args.new_string === "string" &&
    (args.replace_all === undefined || typeof args.replace_all === "boolean")
      ? { before: args.old_string, after: args.new_string, all: args.replace_all === true }
      : undefined;
  const previewedKeys = replacement
    ? ["path", "old_string", "new_string", "replace_all"]
    : [path && "path", command && "command", patch && "patch"];
  const canEditArgs =
    editablePaths.length > 0 && allowed.includes("allow") && isJSONObject(proposal.arguments);
  const showRecordedArgs =
    !canEditArgs &&
    (shellPreview
      ? Object.keys(shellPreview.remaining).length > 0
      : keys.some((key) => !previewedKeys.includes(key)));
  const argsText = canEditArgs || keys.length > 0 ? prettyJSON(args) : "";
  const argsEditor = useApprovalArgsEditor({ originalArgs: canEditArgs ? argsText : "" });
  const { disabled, argsReadOnly, approve, decline, pending, review, confirm, back } =
    useApprovalCardActions(request, runtimeAvailable, canEditArgs ? argsEditor : undefined);
  const reason = [request.prompt, proposal.targetLabel, ...risk.reasons, ...proposal.effects]
    .filter(Boolean)
    .join(" · ");
  const headline = approvalHeadline(t, tool);
  const pathId = useId();
  const describedBy = [descriptionId, path && pathId].filter(Boolean).join(" ");

  return (
    <Surface
      inset="none"
      role="group"
      aria-labelledby={promptId}
      aria-describedby={describedBy || undefined}
      tabIndex={-1}
      data-slot="approval-surface"
      data-chrome-focus=""
      className={stylex.props(ms.cardClip).className}
    >
      <div {...stylex.props(ms.cardHead)}>
        <div {...stylex.props(ac.title)}>
          <div id={promptId} {...stylex.props(ms.identity, vocab.strong, typeStep.uiMd)}>
            <Icon
              name={toolIconFor(tool, path)}
              size="md"
              {...stylex.props(vocab.hold, vocab.muted)}
            />
            <span {...stylex.props(vocab.wrapText)}>{headline}</span>
          </div>
          {reason && (
            <div
              id={descriptionId}
              {...stylex.props(
                ac.reason,
                typeStep.uiSm,
                ac.separate,
                risk.level === "critical" || risk.level === "high" ? toneInk.danger : vocab.muted,
              )}
            >
              {reason}
            </div>
          )}
        </div>
        {path && (
          <bdi
            id={pathId}
            data-copyable=""
            dir="ltr"
            {...stylex.props(ac.target, typeStep.uiSm, face.mono)}
          >
            {path}
          </bdi>
        )}
      </div>

      {(command || patch || replacement || canEditArgs || showRecordedArgs) && (
        <div {...stylex.props(ms.cardBody)}>
          {shellPreview?.purpose && (
            <p data-copyable="" {...stylex.props(vocab.wrapText, typeStep.uiMd)}>
              {shellPreview.purpose}
            </p>
          )}
          {command && (
            <Well as="code" ink="strong" cap="lg">
              {command}
            </Well>
          )}
          {shellPreview && shellPreview.timing.length > 0 && (
            <div {...stylex.props(ac.shellTiming, vocab.muted, typeStep.uiSm)}>
              {shellPreview.timing.map((detail) => (
                <span key={detail}>{detail}</span>
              ))}
            </div>
          )}
          {patch && (
            <Well as="code" wrap="pre" cap="md">
              {patch}
            </Well>
          )}
          {replacement && (
            <Well as="div" cap="md">
              <dl {...stylex.props(ac.editPreview)}>
                <dt {...stylex.props(typeStep.uiSm, vocab.muted)}>{t("approval.edit.before")}</dt>
                <dd {...stylex.props(ac.editText, vocab.ink)}>{replacement.before}</dd>
                <dt {...stylex.props(typeStep.uiSm, vocab.muted)}>{t("approval.edit.after")}</dt>
                <dd {...stylex.props(ac.editText, vocab.ink)}>
                  {replacement.after === "" ? (
                    <span {...stylex.props(typeStep.uiSm, vocab.muted)}>
                      {t("approval.edit.empty")}
                    </span>
                  ) : (
                    replacement.after
                  )}
                </dd>
              </dl>
            </Well>
          )}
          {replacement?.all && (
            <div {...stylex.props(typeStep.uiSm, vocab.muted)}>{t("approval.edit.all")}</div>
          )}
          {canEditArgs && (
            <ApprovalArgsEditor
              editing={argsEditor.editing}
              argsText={argsEditor.argsText}
              invalid={argsEditor.invalid}
              disabled={argsReadOnly}
              onEdit={argsEditor.startEditing}
              onCancel={argsEditor.cancelEditing}
              onTextChange={argsEditor.setArgsText}
            />
          )}
          {showRecordedArgs && (
            <Disclosure defaultOpen={!command && !patch && !replacement}>
              <Disclosure.Heading>
                <Disclosure.Trigger>
                  {t(shellPreview ? "approval.args.additional" : "approval.args.label")}
                  <Disclosure.Indicator />
                </Disclosure.Trigger>
              </Disclosure.Heading>
              <Disclosure.Content>
                <Disclosure.Body>
                  <Well cap="md">
                    {shellPreview ? prettyJSON(shellPreview.remaining) : argsText}
                  </Well>
                </Disclosure.Body>
              </Disclosure.Content>
            </Disclosure>
          )}
        </div>
      )}

      {pending && <p role="status">{t("common.loading")}</p>}
      {review ? (
        <>
          <div {...stylex.props(ms.cardBody)}>
            <strong>{t("approval.preview.title")}</strong>
            <Well cap="lg">
              {prettyJSON({
                target: review.proposal.targetLabel,
                arguments: review.proposal.arguments,
                risk: review.proposal.risk,
                effects: review.proposal.effects,
                rule: review.rule ?? null,
              })}
            </Well>
            {review.conflicts.length > 0 && <p role="alert">{t("rpcError.rule_conflict")}</p>}
          </div>
          <div {...stylex.props(ms.cardActions)}>
            <Button variant="outline" size="sm" onClick={back}>
              {t("common.cancel")}
            </Button>
            <Button
              variant="primary"
              size="sm"
              disabled={disabled || review.conflicts.length > 0}
              onClick={confirm}
            >
              {t("approval.preview.confirm")}
            </Button>
          </div>
        </>
      ) : (
        <div {...stylex.props(ms.cardActions)}>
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
          {allowed.includes("allow") && (
            <Button
              variant="primary"
              size="sm"
              disabled={disabled}
              focusableWhenDisabled
              onMouseDown={retainDraftFocus}
              onClick={() => approve()}
            >
              {t("approval.action.allowOnce")}
            </Button>
          )}
          {allowed.includes("allow") && remember.length > 0 && (
            <Dropdown>
              <Button
                focusableWhenDisabled
                aria-label={t("approval.action.allowOptions")}
                variant="ghost"
                size="sm"
                isIconOnly
                disabled={disabled}
              >
                <Icon name="chevron-down" size="xs" />
              </Button>
              <Dropdown.Popover placement="bottom end">
                <Dropdown.Menu>
                  {remember.map((choice) => (
                    <Dropdown.Item key={choice.id} onClick={() => approve(choice.id)}>
                      <span {...stylex.props(vocab.truncate)}>{choice.label}</span>
                    </Dropdown.Item>
                  ))}
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>
          )}
        </div>
      )}
    </Surface>
  );
}
