import * as stylex from "@stylexjs/stylex";
import { Activity, type ReactNode } from "react";
import type { Proposal, Risk } from "@flame/runtime-client/wire";
import { isJSONObject, prettyJSON } from "@frame/sdk/json";
import { approvalHeadline, builtinToolName } from "@/features/agent/public/messagePresentation";
import { toolIconFor } from "@/features/agent/public/toolIcon";
import { useToolSource } from "@/features/plugins/public/tools";
import { BUILTIN_TOOLS } from "@/foundation/protocolValues.generated";
import { isMessageKey, useT, type Translate } from "@/lib/i18n/index";
import { Icon, Well } from "@/ui/index";
import { useScrollReach } from "@/ui/atoms/use-scroll-reach";
import { useStepResize } from "@/ui/atoms/use-step-resize";
import { Disclosure, ScrollFrame, vocab } from "@flame/ui";
import { color, face, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { shellApprovalPreview } from "./shellApprovalPreview";
import { messageStyles as ms } from "../messageStyles";
import type { ApprovalEditField } from "../../application/approvalArgsEditor";

const styles = stylex.create({
  head: { flexWrap: "wrap", justifyContent: "space-between" },
  risk: { flexWrap: "wrap", overflowWrap: "anywhere" },
  timing: { display: "flex", flexWrap: "wrap", columnGap: space.s4, rowGap: space.s1 },
  change: {
    overflow: "clip",
    borderRadius: radius.sm,
    fontVariantLigatures: "none",
    backgroundColor: surface.surfaceTertiary,
    margin: 0,
  },
  line: { display: "flex" },
  sign: { width: "2.5em", textAlign: "center", paddingBlockStart: space.s1_5 },
  pane: {
    display: "flex",
    flex: 1,
    minWidth: 0,
    maxHeight: `calc(8lh + 2 * ${space.s1_5})`,
    margin: 0,
  },
  value: { paddingInline: space.s3, paddingBlock: space.s1_5 },
  removed: { backgroundColor: surface.dangerSoft, color: color.dangerSoftForeground },
  added: { backgroundColor: surface.successSoft, color: color.successSoftForeground },
  editText: { margin: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

function ChangeLine({ text, added = false }: { text: string; added?: boolean }) {
  const t = useT();
  const label = t(added ? "approval.edit.after" : "approval.edit.before");
  const { props, vertical } = useScrollReach();
  return (
    <div {...stylex.props(styles.line)}>
      <dt {...stylex.props(styles.sign, added ? styles.added : styles.removed)}>
        <span className="sr-only">{label}</span>
        <span aria-hidden="true">{added ? "+" : "−"}</span>
      </dt>
      <dd {...stylex.props(styles.pane)}>
        <ScrollFrame
          {...props}
          role={vertical ? "region" : undefined}
          aria-label={vertical ? label : undefined}
        >
          <div data-copyable="" {...stylex.props(styles.editText, styles.value, vocab.ink)}>
            {text || (
              <span {...stylex.props(face.text, typeStep.uiSm, vocab.muted)}>
                {t("approval.edit.empty")}
              </span>
            )}
          </div>
        </ScrollFrame>
      </dd>
    </div>
  );
}

function Replacement({ before, after }: { before: string; after?: string }) {
  // A long original must never push the proposed command or edit below the fold.
  return (
    <dl dir="ltr" {...stylex.props(styles.change, face.mono, typeStep.code)}>
      <ChangeLine text={before} />
      {after !== undefined && <ChangeLine text={after} added />}
    </dl>
  );
}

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
  const replacement =
    builtin === "edit" &&
    path &&
    typeof args.old_string === "string" &&
    args.old_string &&
    typeof args.new_string === "string" &&
    (args.replace_all === undefined || typeof args.replace_all === "boolean")
      ? { before: args.old_string, after: args.new_string, all: args.replace_all === true }
      : undefined;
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
        <div id={titleId} {...stylex.props(vocab.line, vocab.strong, typeStep.uiMd)}>
          <Icon name={toolIconFor(tool, path)} size="md" {...stylex.props(vocab.hold)} />
          <span {...stylex.props(vocab.wrapText)}>{headline}</span>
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
            styles.risk,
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
      <div ref={body} {...stylex.props(ms.cardBody)}>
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
        {replacement && step !== "json" && (
          <Replacement
            before={replacement.before}
            after={step === "new_string" ? undefined : replacement.after}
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
              <Replacement before={previousCommand} after={command} />
            ) : (
              command && (
                <Well as="code" ink="strong" cap="md">
                  {command}
                </Well>
              )
            )}
            {shell && shell.timing.length > 0 && (
              <div {...stylex.props(styles.timing, vocab.muted, typeStep.uiSm)}>
                {shell.timing.map((detail) => (
                  <span key={detail}>{detail}</span>
                ))}
              </div>
            )}
            {patch && (
              <Well as="code" wrap="pre" cap="md">
                {patch}
              </Well>
            )}
            {extra !== undefined &&
              (command || patch || replacement ? (
                <Disclosure defaultOpen>
                  <Disclosure.Heading>
                    <Disclosure.Trigger>
                      {t("approval.args.additional")}
                      <Disclosure.Indicator />
                    </Disclosure.Trigger>
                  </Disclosure.Heading>
                  <Disclosure.Content>
                    <Disclosure.Body>
                      <Well cap="sm">{prettyJSON(extra)}</Well>
                    </Disclosure.Body>
                  </Disclosure.Content>
                </Disclosure>
              ) : (
                <Well cap="md" ink="strong">
                  {prettyJSON(extra)}
                </Well>
              ))}
          </>
        )}
      </div>
    </>
  );
}
