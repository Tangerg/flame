import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import { prettyJSON } from "@frame/sdk/json";
import { toolIconFor } from "@/features/agent/public/toolIcon";
import { approvalDecisionLabel, approvalReasonLabel } from "@/features/agent/public/messagePresentation";
import { type ApprovalDecision } from "@/features/agent/public/hitl";
import { type RememberScope } from "@/features/agent/public/hitl";
import type { ContentBlock } from "@/features/agent/public/contentBlock";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useT, type MessageKey } from "@/lib/i18n/index";
import { DropdownMenu } from "@/ui/index";
import { Icon } from "@/ui/index";
import { Surface } from "@/ui/index";
import { Well } from "@/ui/index";
import { AgentActivityDisclosure, SETTLED_APPROVAL_SLOT } from "@/ui/agent/index";
import { Button, Disclosure, vocab } from "@flame/ui";
import { useApprovalArgsEditor } from "@/features/chat/message/application/approvalArgsEditor";
import { useApprovalCardActions } from "@/features/chat/message/application/approvalCardActions";
import { ApprovalArgsEditor } from "@/features/chat/message/ui/cards/ApprovalArgsEditor";
import { approvalHeadline } from "@/features/chat/message/ui/cards/approvalHeadline";
import { shellApprovalPreview } from "@/features/chat/message/ui/cards/shellApprovalPreview";
import { face, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { messageStyles as ms } from "@/features/chat/message/ui/messageStyles";
const ac = stylex.create({
  actionLabel: { display: "flex", alignItems: "center" },
  settled: { minInlineSize: 0 },
  target: { display: "block", marginBlockStart: space.s1_5, overflowWrap: "anywhere" },
  reason: { marginBlockStart: space.s1_5, overflowWrap: "anywhere" },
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
  request: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingTop: space.s1,
    paddingBottom: space.s0_5,
  },
});

interface Props {
  sessionId: string;
  resumeRunId?: string;
  decision?: ApprovalDecision;
  tool: Extract<ContentBlock, { kind: "approval" }>["tool"];
  reason: string;
  itemId?: string;
  rememberable?: boolean;
}

const REMEMBER_ACTIONS: readonly {
  scope: RememberScope;
  labelKey: MessageKey;
}[] = [
  { scope: "session", labelKey: "approval.action.allowSession" },
  { scope: "workspace", labelKey: "approval.action.allowWorkspace" },
  { scope: "global", labelKey: "approval.action.allowGlobal" },
];

export function ApprovalCard({
  sessionId,
  resumeRunId,
  decision,
  tool,
  reason,
  itemId,
  rememberable = false,
}: Props) {
  const t = useT();
  const promptId = useId();
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const [requestOpen, setRequestOpen] = useState(false);
  const descriptionId = useId();
  const args = tool.arguments;
  const keys = Object.keys(args);
  const path =
    (tool.category === "edit" || tool.category === "read") &&
    typeof args.path === "string" &&
    args.path
      ? args.path
      : undefined;
  const command =
    typeof args.command === "string" && args.command.trim() ? args.command : undefined;
  const shellPreview =
    command && tool.name === "shell" && tool.category === "shell"
      ? shellApprovalPreview(t, args)
      : undefined;
  const patch =
    tool.category === "edit" &&
    tool.name === "apply_patch" &&
    typeof args.patch === "string" &&
    args.patch
      ? args.patch
      : undefined;
  const replacement =
    tool.category === "edit" &&
    tool.name === "edit" &&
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
  const canEditArgs = tool.category === undefined || tool.category === "task";
  const showRecordedArgs =
    !canEditArgs &&
    (shellPreview
      ? Object.keys(shellPreview.remaining).length > 0
      : keys.some((key) => !previewedKeys.includes(key)));
  const argsText = canEditArgs || keys.length > 0 ? prettyJSON(args) : "";
  const argsEditor = useApprovalArgsEditor({ originalArgs: canEditArgs ? argsText : "" });
  const { disabled, argsReadOnly, approve, decline } = useApprovalCardActions({
    sessionId,
    resumeRunId,
    itemId,
    argsEditor: canEditArgs ? argsEditor : undefined,
    runtimeAvailable,
  });

  const headline = approvalHeadline(t, tool.name, tool.category);
  const explanation = approvalReasonLabel(t, reason);

  // The receipt keeps the request's own title, so adjacent decisions stay distinguishable
  // after the card collapses and when the session is reopened.
  if (decision === "approve" || decision === "deny") {
    const receipt = `${approvalDecisionLabel(t, decision)} · ${explanation || headline}`;
    const target = path ?? command?.split("\n", 1)[0];
    return (
      <div
        role="status"
        aria-label={receipt}
        tabIndex={-1}
        data-slot={SETTLED_APPROVAL_SLOT}
        data-chrome-focus=""
        {...stylex.props(ac.settled)}
      >
        <AgentActivityDisclosure
          icon={decision === "approve" ? "check" : "x"}
          shell="line"
          ink="dim"
          label={receipt}
          revealClippedLabel
          detail={target ? <span {...stylex.props(face.mono)}>{target}</span> : undefined}
          open={requestOpen}
          onOpenChange={setRequestOpen}
          contentClassName={stylex.props(ac.request).className}
        >
          {command || argsText ? (
            <>
              {command && (
                <Well as="code" ink="strong" cap="lg">
                  {command}
                </Well>
              )}
              {argsText && <Well cap="lg">{argsText}</Well>}
            </>
          ) : undefined}
        </AgentActivityDisclosure>
      </div>
    );
  }
  if (resumeRunId === undefined) return null;

  return (
    <Surface
      variant="card"
      inset="none"
      role="group"
      aria-labelledby={promptId}
      aria-describedby={path || explanation ? descriptionId : undefined}
      tabIndex={-1}
      data-slot="approval-surface"
      data-chrome-focus=""
      className={stylex.props(ms.cardClip).className}
    >
      <div {...stylex.props(ms.cardHead)}>
        <div id={promptId} {...stylex.props(ms.identity, vocab.strong, typeStep.uiMd)}>
          <Icon
            name={toolIconFor(tool.name)}
            size="sm"
            className={stylex.props(vocab.hold, vocab.faint).className}
          />
          <span {...stylex.props(vocab.wrapText)}>{headline}</span>
        </div>
        {(path || explanation) && (
          <div id={descriptionId}>
            {path && (
              <bdi dir="ltr" {...stylex.props(ac.target, typeStep.uiSm, face.mono)}>
                {path}
              </bdi>
            )}
            {explanation && (
              <div {...stylex.props(ac.reason, vocab.muted, typeStep.uiSm)}>{explanation}</div>
            )}
          </div>
        )}
      </div>

      {(command || patch || replacement || canEditArgs || showRecordedArgs) && (
        <div {...stylex.props(ms.cardBody)}>
          {shellPreview?.purpose && (
            <p {...stylex.props(vocab.wrapText, typeStep.uiMd)}>{shellPreview.purpose}</p>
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
            <Disclosure
              title={t(shellPreview ? "approval.args.additional" : "approval.args.label")}
              defaultOpen={!command && !patch && !replacement}
            >
              <Well cap="md">{shellPreview ? prettyJSON(shellPreview.remaining) : argsText}</Well>
            </Disclosure>
          )}
        </div>
      )}

      <div {...stylex.props(ms.cardActions)}>
        <Button
          variant="outline"
          size="sm"
          disabled={disabled}
          focusableWhenDisabled
          onClick={decline}
        >
          {t("approval.action.deny")}
        </Button>
        <div
          role="group"
          aria-label={t("approval.action.allowOptions")}
          className={stylex.props(ac.actionLabel).className}
        >
          <Button
            variant="primary"
            size="sm"
            disabled={disabled}
            focusableWhenDisabled
            join={rememberable ? "start" : undefined}
            onClick={() => approve()}
          >
            {t("approval.action.allowOnce")}
          </Button>
          {rememberable && (
            <DropdownMenu.Root>
              <DropdownMenu.Trigger
                disabled={disabled}
                render={
                  <Button
                    variant="primary"
                    size="icon-sm"
                    focusableWhenDisabled
                    aria-label={t("approval.action.allowOptions")}
                    join="end"
                  >
                    <Icon name="chevron-down" size="xs" />
                  </Button>
                }
              />
              <DropdownMenu.Content align="end" sideOffset={4}>
                {REMEMBER_ACTIONS.map((action) => (
                  <DropdownMenu.Item
                    key={action.scope}
                    onClick={() => approve(action.scope)}
                    layout="pickPlain"
                  >
                    <span {...stylex.props(vocab.truncate)}>{t(action.labelKey)}</span>
                  </DropdownMenu.Item>
                ))}
              </DropdownMenu.Content>
            </DropdownMenu.Root>
          )}
        </div>
      </div>
    </Surface>
  );
}
