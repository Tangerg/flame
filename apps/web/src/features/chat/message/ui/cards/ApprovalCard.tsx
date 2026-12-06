import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import { prettyJSON } from "@frame/sdk/json";
import { toolFamilyId } from "@/features/agent/public/toolFamilies";
import { toolIconFor } from "@/features/agent/public/toolIcon";
import { type ApprovalDecision } from "@/features/agent/public/hitl";
import { type RememberScope } from "@/features/agent/public/hitl";
import type { ToolCategory } from "@/foundation/protocolValues.generated";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useT, type Translate, type MessageKey } from "@/lib/i18n/index";
import { DropdownMenu } from "@/ui/index";
import { Icon, type IconName } from "@/ui/index";
import { Surface } from "@/ui/index";
import { Well } from "@/ui/index";
import { AgentActivityDisclosure } from "@/ui/agent/index";
import { Button, vocab } from "@flame/ui";
import { useApprovalArgsEditor } from "@/features/chat/message/application/approvalArgsEditor";
import { useApprovalCardActions } from "@/features/chat/message/application/approvalCardActions";
import { ApprovalArgsEditor } from "@/features/chat/message/ui/cards/ApprovalArgsEditor";
import { approvalHeadline } from "@/features/chat/message/ui/cards/approvalHeadline";
import { face, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { messageStyles as ms } from "@/features/chat/message/ui/messageStyles";
export const SETTLED_APPROVAL_SLOT = "approval-settled";

const ac = stylex.create({
  actionLabel: { display: "flex", alignItems: "center" },
  settled: { minInlineSize: 0 },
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
  toolName?: string;
  category?: ToolCategory;
  cmd: string;
  reason: string;
  itemId?: string;
  args?: Record<string, unknown>;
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
  toolName,
  category,
  cmd,
  reason,
  itemId,
  args,
  rememberable = false,
}: Props) {
  const t = useT();
  const promptId = useId();
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const [requestOpen, setRequestOpen] = useState(false);
  const hasArgs = args !== undefined;
  const argsEditor = useApprovalArgsEditor({
    originalArgs: hasArgs ? prettyJSON(args) : "",
  });
  const { disabled, argsReadOnly, approve, decline } = useApprovalCardActions({
    sessionId,
    resumeRunId,
    itemId,
    argsEditor: hasArgs ? argsEditor : undefined,
    runtimeAvailable,
  });

  const title = reason.trim() || approvalHeadline(t, toolName, category);

  // The receipt keeps the request's own title, so adjacent decisions stay distinguishable
  // after the card collapses and when the session is reopened.
  if (decision === "approve" || decision === "deny") {
    const receipt = `${t(
      decision === "approve" ? "approval.settled.approved" : "approval.settled.declined",
    )} · ${title}`;
    const command = cmd.trim();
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
          detail={
            command ? (
              <span {...stylex.props(face.mono)}>{command.split("\n", 1)[0]}</span>
            ) : undefined
          }
          open={requestOpen}
          onOpenChange={setRequestOpen}
          contentClassName={stylex.props(ac.request).className}
        >
          {command || hasArgs ? (
            <>
              {command && (
                <Well as="code" ink="strong" cap="lg">
                  {cmd}
                </Well>
              )}
              {hasArgs && (
                <Well as="code" cap="lg">
                  {prettyJSON(args)}
                </Well>
              )}
            </>
          ) : undefined}
        </AgentActivityDisclosure>
      </div>
    );
  }
  if (resumeRunId === undefined) return null;

  const identity = approvalIdentity(t, toolName);

  return (
    <Surface
      variant="card"
      inset="none"
      role="group"
      aria-labelledby={promptId}
      data-slot="approval-surface"
      className={stylex.props(ms.cardClip).className}
    >
      <div {...stylex.props(ms.cardHead)}>
        <div {...stylex.props(ms.identity, typeStep.uiSm)}>
          <Icon
            name={identity.icon}
            size="sm"
            className={stylex.props(vocab.hold, vocab.faint).className}
          />
          <span {...stylex.props(vocab.truncate)}>{identity.label}</span>
        </div>
        <div id={promptId} {...stylex.props(ms.cardPrompt, typeStep.uiMd)}>
          {title}
        </div>
      </div>

      {(cmd.trim() || hasArgs) && (
        <div {...stylex.props(ms.cardBody)}>
          {cmd.trim() && (
            <Well as="code" ink="strong" cap="lg">
              {cmd}
            </Well>
          )}
          {hasArgs && (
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

function approvalIdentity(
  t: Translate,
  toolName: string | undefined,
): { icon: IconName; label: string } {
  if (!toolName) {
    return { icon: "shield", label: t("approval.identity.permission") };
  }
  const family = toolFamilyId(toolName);
  return {
    icon: toolIconFor(toolName),
    label: family === undefined ? toolName : t(`tools.family.${family}`),
  };
}
