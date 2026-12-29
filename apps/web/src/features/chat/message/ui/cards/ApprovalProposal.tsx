import * as stylex from "@stylexjs/stylex";
import { Activity, type ReactNode } from "react";
import type { Proposal, Risk } from "@flame/runtime-client/wire";
import { equalJSON, isJSONObject, prettyJSON } from "@frame/sdk/json";
import { approvalHeadline, builtinToolName } from "@/features/agent/public/messagePresentation";
import { toolIconFor } from "@/features/agent/public/toolIcon";
import { useToolSource } from "@/features/plugins/public/tools";
import { BUILTIN_TOOLS } from "@/foundation/protocolValues.generated";
import { isMessageKey, useT, type Translate } from "@/lib/i18n/index";
import {
  InspectorSection,
  originalFileProposal,
  readReplacement,
  changeLabels,
} from "@/features/chat/public/tools/rendering";
import { Icon } from "@/ui/index";
import { useStepResize } from "@/ui/atoms/use-step-resize";
import { Disclosure, LiteralBlock, LiteralChange, vocab } from "@flame/ui";
import { face, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { shellApprovalPreview } from "./shellApprovalPreview";
import { messageStyles as ms } from "../messageStyles";
import type { ApprovalEditField } from "../../application/approvalArgsEditor";

const styles = stylex.create({
  head: { flexWrap: "wrap", justifyContent: "space-between" },
  wrap: { flexWrap: "wrap", overflowWrap: "anywhere", rowGap: space.s1 },
  timing: { display: "flex", flexWrap: "wrap", columnGap: space.s4, rowGap: space.s1 },
  comparison: { "--literal-max-height": "27dvh" },
  revised: { marginBlockStart: space.s2_5 },
  editText: { margin: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

function explainRisk({ reasons }: Risk, t: Translate) {
  return reasons
    .map((reason) => {
      const key = `approval.reason.${reason}`;
      return isMessageKey(key) ? t(key) : reason;
    })
    .join(" · ");
}

export function ApprovalProposal({
  original,
  preview,
  editing,
  titleId,
  descriptionId,
  children,
}: {
  original: Proposal;
  preview?: Proposal;
  editing?: ApprovalEditField;
  titleId: string;
  descriptionId: string;
  children?: ReactNode;
}) {
  const t = useT();
  const proposal = preview ?? original;
  const step = preview ? "review" : (editing ?? "read");
  const body = useStepResize(step);
  const { tool: source, title, targetLabel, risk } = proposal;
  const tool = {
    name: source.name,
    title,
    source,
    ...(source.origin === "builtin" ? BUILTIN_TOOLS[source.name] : {}),
  };
  const builtin = builtinToolName(tool);
  const args = isJSONObject(proposal.arguments) ? proposal.arguments : {};
  const path =
    (tool.category === "edit" || tool.category === "read") && typeof args.path === "string"
      ? args.path
      : undefined;
  const command =
    builtin === "shell" && typeof args.command === "string" && args.command.trim()
      ? args.command
      : undefined;
  const shell = command ? shellApprovalPreview(t, args) : undefined;
  const submitted = isJSONObject(original.arguments) ? original.arguments : undefined;
  const previousCommand =
    preview && command && typeof submitted?.command === "string" && submitted.command !== command
      ? submitted.command
      : undefined;
  const oldPurpose = previousCommand && args.description === submitted?.description;
  const patch =
    builtin === "apply_patch" && typeof args.patch === "string" ? args.patch : undefined;
  const previous =
    preview && !equalJSON(submitted, args) && originalFileProposal(builtin, submitted, t);
  const replacement = builtin === "edit" && path ? readReplacement(args) : undefined;
  const remaining = shell?.remaining ?? { ...args };
  if (path) delete remaining.path;
  if (patch) delete remaining.patch;
  if (replacement) {
    delete remaining.old_string;
    delete remaining.new_string;
    delete remaining.replace_all;
  }
  const extra = !isJSONObject(proposal.arguments)
    ? proposal.arguments
    : Object.keys(remaining).length
      ? remaining
      : undefined;
  const headline = approvalHeadline(t, tool);
  const origin = useToolSource()(source);
  // Only a built-in tool names what it acts on; the label of others is their own name.
  const target =
    source.origin === "builtin" && ![command, path, source.name].includes(targetLabel)
      ? targetLabel
      : undefined;
  const reason = explainRisk(risk, t);
  const critical = risk.level === "critical";

  return (
    <>
      <div {...stylex.props(ms.cardHead, vocab.line, styles.head)}>
        <div id={titleId} {...stylex.props(vocab.line, styles.wrap, vocab.strong, typeStep.uiMd)}>
          <span {...stylex.props(vocab.line)}>
            <Icon name={toolIconFor(tool, path)} size="md" {...stylex.props(vocab.hold)} />
            <span>{headline}</span>
          </span>
          {path && (
            <bdi
              data-copyable=""
              dir="ltr"
              {...stylex.props(styles.editText, typeStep.uiMd, face.mono)}
            >
              {path}
            </bdi>
          )}
        </div>
        <div
          id={descriptionId}
          {...stylex.props(
            vocab.line,
            styles.wrap,
            typeStep.uiSm,
            critical ? vocab.danger : vocab.muted,
          )}
        >
          {reason && <span>{reason}</span>}
          <span
            {...stylex.props(
              vocab.lineTight,
              critical && vocab.strong,
              risk.level === "high" && vocab.warning,
            )}
          >
            <Icon name="shield-alert" size="sm" />
            {t(`approval.risk.${risk.level}`)}
          </span>
        </div>
      </div>
      <div ref={body} {...stylex.props(ms.cardBody, previous && styles.comparison)}>
        {origin && (
          <bdi dir="ltr" {...stylex.props(vocab.wrapText, typeStep.uiSm, vocab.muted)}>
            {origin}
          </bdi>
        )}
        {target && (
          <bdi
            data-copyable=""
            dir="ltr"
            {...stylex.props(styles.editText, typeStep.uiSm, face.mono)}
          >
            {target}
          </bdi>
        )}
        {previous && (
          <InspectorSection
            label={t("approval.args.original")}
            collapsedLabel={t("approval.args.showOriginal")}
          >
            {previous}
            <div {...stylex.props(styles.revised, typeStep.uiSm, vocab.muted)}>
              {t("approval.args.revised")}
            </div>
          </InspectorSection>
        )}
        {replacement && step !== "json" && (
          <LiteralChange
            labels={changeLabels(t)}
            original={replacement.before}
            revised={step === "new_string" ? undefined : replacement.after}
          />
        )}
        {children && <Activity mode={preview ? "hidden" : "visible"}>{children}</Activity>}
        {replacement?.all && (
          <div {...stylex.props(typeStep.uiSm, vocab.muted)}>{t("approval.edit.all")}</div>
        )}
        {(step === "read" || step === "review") && (
          <>
            {shell?.purpose && !oldPurpose && shell.purpose !== command && (
              <p data-copyable="" {...stylex.props(vocab.wrapText, typeStep.uiMd)}>
                {shell.purpose}
              </p>
            )}
            {command && previousCommand ? (
              <LiteralChange
                labels={changeLabels(t)}
                original={previousCommand}
                revised={command}
              />
            ) : (
              command && <LiteralBlock label={t("approval.args.command")} text={command} />
            )}
            {shell && shell.timing.length > 0 && (
              <div {...stylex.props(styles.timing, vocab.muted, typeStep.uiSm)}>
                {shell.timing.map((detail) => (
                  <span key={detail}>{detail}</span>
                ))}
              </div>
            )}
            {patch && <LiteralBlock diff text={patch} label={t("approval.args.patch")} />}
            {extra !== undefined &&
              (command || patch || replacement ? (
                <Disclosure defaultOpen summary={t("approval.args.additional")}>
                  <LiteralBlock label={t("approval.args.additional")} text={prettyJSON(extra)} />
                </Disclosure>
              ) : (
                <LiteralBlock label={t("approval.args.label")} text={prettyJSON(extra)} />
              ))}
          </>
        )}
      </div>
    </>
  );
}
