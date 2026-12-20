import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { prettyJSON } from "@frame/sdk/json";
import { approvalHeadline, builtinToolName } from "@/features/agent/public/messagePresentation";
import { toolIconFor } from "@/features/agent/public/toolIcon";
import { type RememberScope } from "@/features/agent/public/hitl";
import type { Interrupt } from "@flame/runtime-client/wire";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useT, type MessageKey } from "@/lib/i18n/index";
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

interface Props {
  sessionId: string;
  resumeRunId: string;
  request: Extract<Interrupt, { type: "approval" }>;
}

const REMEMBER_ACTIONS: readonly {
  scope: RememberScope;
  labelKey: MessageKey;
}[] = [
  { scope: "session", labelKey: "approval.action.allowSession" },
  { scope: "workspace", labelKey: "approval.action.allowWorkspace" },
  { scope: "global", labelKey: "approval.action.allowGlobal" },
];

export function ApprovalCard({ sessionId, resumeRunId, request }: Props) {
  const {
    itemId,
    payload: { tool, cause },
  } = request;
  const t = useT();
  const promptId = useId();
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const descriptionId = useId();
  const builtin = builtinToolName(tool);
  const args = tool.arguments;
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

  const reason = t(`approval.reason.${cause}`);
  const workspaceCommand = builtin === "shell" && cause === "workspaceCommand";
  const headline = workspaceCommand ? reason : approvalHeadline(t, tool);
  const ordinary =
    cause === "workspaceWrite" || cause === "workspaceCommand" || cause === "networkAccess";
  const pathId = useId();
  const describedBy = [!workspaceCommand && descriptionId, path && pathId]
    .filter(Boolean)
    .join(" ");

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
          {!workspaceCommand && (
            <div
              id={descriptionId}
              {...stylex.props(
                ac.reason,
                typeStep.uiSm,
                !ordinary && ac.separate,
                cause === "catastrophicCommand" ? toneInk.danger : vocab.muted,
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

      <div {...stylex.props(ms.cardActions)}>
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
              {REMEMBER_ACTIONS.map((action) => (
                <Dropdown.Item key={action.scope} onClick={() => approve(action.scope)}>
                  <span {...stylex.props(vocab.truncate)}>{t(action.labelKey)}</span>
                </Dropdown.Item>
              ))}
            </Dropdown.Menu>
          </Dropdown.Popover>
        </Dropdown>
      </div>
    </Surface>
  );
}
