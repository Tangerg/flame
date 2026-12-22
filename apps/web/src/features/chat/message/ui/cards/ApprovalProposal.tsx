import * as stylex from "@stylexjs/stylex";
import { Activity, type ReactNode, useLayoutEffect, useRef } from "react";
import type { Proposal } from "@flame/runtime-client/wire";
import { isJSONObject, prettyJSON } from "@frame/sdk/json";
import { describeApprovalRuleTool } from "@/features/agent/public/approvalPolicy";
import { approvalHeadline, builtinToolName } from "@/features/agent/public/messagePresentation";
import { toolIconFor } from "@/features/agent/public/toolIcon";
import { BUILTIN_TOOLS } from "@/foundation/protocolValues.generated";
import { useAppearanceProjection, useMotionScale } from "@/lib/appearance";
import { isMessageKey, useT, type Translate } from "@/lib/i18n/index";
import { Icon, Well } from "@/ui/index";
import { useScrollReach } from "@/ui/atoms/use-scroll-reach";
import { Disclosure, vocab } from "@flame/ui";
import { color, face, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { shellApprovalPreview } from "./shellApprovalPreview";
import { messageStyles as ms } from "../messageStyles";
import type { ApprovalEditField } from "../../application/approvalArgsEditor";

const styles = stylex.create({
  head: { flexWrap: "wrap", justifyContent: "space-between" },
  risk: { flexWrap: "wrap", overflowWrap: "anywhere" },
  timing: { display: "flex", flexWrap: "wrap", columnGap: space.s4, rowGap: space.s1 },
  change: {
    maxHeight: "12lh",
    overflow: "auto",
    borderRadius: radius.sm,
    margin: 0,
  },
  line: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr)",
    alignItems: "baseline",
    columnGap: space.s3,
    paddingInline: space.s3,
    paddingBlock: space.s1_5,
  },
  removed: { backgroundColor: surface.dangerSoft, color: color.dangerSoftForeground },
  added: { backgroundColor: surface.successSoft, color: color.successSoftForeground },
  editText: { margin: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

function useProposalHeight(step: ApprovalEditField | "read" | "review") {
  const body = useRef<HTMLDivElement>(null);
  const height = useRef(0);
  const appearance = useAppearanceProjection();
  const scale = useMotionScale();
  useLayoutEffect(() => {
    const node = body.current;
    if (!node || !scale) return;
    // Track typing and manual resizing without animating either. A mode
    // change starts at the last painted height, even after a quick Escape.
    const observer = new ResizeObserver(([entry]) => {
      height.current = entry!.borderBoxSize[0]!.blockSize;
    });
    observer.observe(node);
    const from = height.current;
    const to = node.getBoundingClientRect().height;
    const { fastMs, easeOut } = appearance.read().motion;
    const transition =
      from && Math.abs(to - from) > 1
        ? node.animate(
            { height: [`${from}px`, `${to}px`], overflow: ["clip", "clip"] },
            {
              duration: fastMs * scale,
              easing: `cubic-bezier(${easeOut.join(",")})`,
            },
          )
        : undefined;
    return () => {
      observer.disconnect();
      transition?.cancel();
    };
  }, [step, appearance, scale]);
  return body;
}

function Replacement({ before, after }: { before: string; after?: string }) {
  const t = useT();
  const scroll = useScrollReach();
  return (
    <dl dir="ltr" {...scroll.props} {...stylex.props(styles.change, face.mono, typeStep.code)}>
      <div {...stylex.props(styles.line, styles.removed)}>
        <dt>
          <span className="sr-only">{t("approval.edit.before")}</span>
          <span aria-hidden="true">−</span>
        </dt>
        <dd data-copyable="" {...stylex.props(styles.editText, vocab.ink)}>
          {before}
        </dd>
      </div>
      {after !== undefined && (
        <div {...stylex.props(styles.line, styles.added)}>
          <dt>
            <span className="sr-only">{t("approval.edit.after")}</span>
            <span aria-hidden="true">+</span>
          </dt>
          <dd data-copyable="" {...stylex.props(styles.editText, vocab.ink)}>
            {after || (
              <span {...stylex.props(face.text, typeStep.uiSm, vocab.muted)}>
                {t("approval.edit.empty")}
              </span>
            )}
          </dd>
        </div>
      )}
    </dl>
  );
}

function explainRisk({ risk, effects }: Proposal, t: Translate) {
  const reasons = risk.reasons.map((reason) => {
    const key = `approval.reason.${reason}`;
    return isMessageKey(key) ? t(key) : reason;
  });
  for (const effect of effects) {
    if (
      (effect === "exec" && risk.reasons.includes("workspaceCommand")) ||
      (effect === "write" && risk.reasons.includes("workspaceWrite")) ||
      (effect === "network" && risk.reasons.includes("networkAccess"))
    )
      continue;
    const key = `approval.effect.${effect}`;
    reasons.push(isMessageKey(key) ? t(key) : effect);
  }
  return reasons.join(" · ");
}

export function ApprovalProposal({
  original,
  preview,
  editing,
  prompt,
  titleId,
  descriptionId,
  children,
}: {
  original: Proposal;
  preview?: Proposal;
  editing?: ApprovalEditField;
  prompt: string;
  titleId: string;
  descriptionId: string;
  children?: ReactNode;
}) {
  const t = useT();
  const proposal = preview ?? original;
  const step = preview ? "review" : (editing ?? "read");
  const body = useProposalHeight(step);
  const { tool: source, targetLabel, risk } = proposal;
  const tool = {
    name: source.name,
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
  const oldPurpose =
    preview &&
    isJSONObject(original.arguments) &&
    command !== original.arguments.command &&
    args.description === original.arguments.description;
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
  const origin = describeApprovalRuleTool(source);
  const target =
    targetLabel !== command && targetLabel !== path && targetLabel !== tool.name
      ? targetLabel
      : undefined;
  const description =
    prompt !== tool.title && prompt !== headline && prompt !== tool.name && prompt !== targetLabel
      ? prompt
      : undefined;
  const reason = explainRisk(proposal, t);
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
        {description && <p {...stylex.props(vocab.wrapText, typeStep.uiMd)}>{description}</p>}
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
            {command && (
              <Well as="code" ink="strong" cap="md">
                {command}
              </Well>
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
