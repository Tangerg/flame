import { type Translate, type MessageKey } from "@/lib/i18n/index";

import {
  type GateVerdict,
  type Gate,
  type ApprovalMode,
  type GateOperation,
} from "@flame/runtime-client/wire";
import { type Rule } from "@/features/agent/application/approvalPolicyQueries";
export const APPROVAL_MODE_LABEL_KEY: Record<ApprovalMode, MessageKey> = {
  safe: "approvals.mode.safe",
  balanced: "approvals.mode.balanced",
  auto: "approvals.mode.auto",
  yolo: "approvals.mode.yolo",
};

const TOOL_CLASS_KEY: Record<GateOperation, MessageKey> = {
  read: "approvals.toolClass.read",
  edit: "approvals.toolClass.write",
  shell: "approvals.toolClass.exec",
  external: "approvals.toolClass.external",
  network: "approvals.toolClass.network",
};

const GATE_KEY: Record<GateVerdict, MessageKey> = {
  allow: "approvals.gate.pass",
  ask: "approvals.gate.prompt",
  review: "approvals.gate.review",
  deny: "approvals.gate.deny",
};

export function describeApprovalModeGates(gates: readonly Gate[], t: Translate): string[] {
  return gates.map(({ operation, verdict }) =>
    t("approvals.gate.entry", {
      toolClass: t(TOOL_CLASS_KEY[operation]),
      gate: t(GATE_KEY[verdict]),
    }),
  );
}

export function describeApprovalMode(gates: readonly Gate[], t: Translate, locale: string): string {
  const groups = new Map<GateVerdict, string[]>();
  for (const { operation, verdict } of gates) {
    const classes = groups.get(verdict) ?? [];
    classes.push(t(TOOL_CLASS_KEY[operation]));
    groups.set(verdict, classes);
  }
  const list = new Intl.ListFormat(locale);
  return Array.from(groups, ([gate, classes]) =>
    t("approvals.gate.entry", { toolClass: list.format(classes), gate: t(GATE_KEY[gate]) }),
  ).join(" · ");
}

// A rule over all arguments and a built-in tool are the defaults, so only a narrower subject
// or an MCP source has anything to say. The label stays: an exact value may contain glob characters.
export function describeApprovalSubject(
  subject: Rule["subject"],
  t: Translate,
): { label: string; value: string } | undefined {
  if (subject.kind === "all") return undefined;
  const value =
    subject.kind === "glob"
      ? subject.value
      : (subject.names?.join(", ") ?? subject.digest ?? subject.value);
  if (!value) throw new Error("approval subject has no matching value");
  return { label: t(`approvals.subject.${subject.kind}`), value };
}

export function describeApprovalRuleTool(tool: Rule["tool"]): string | undefined {
  switch (tool.origin) {
    case "builtin":
      return undefined;
    case "mcp":
      return tool.serverId;
    case "plugin":
      return tool.source.installationId;
  }
}
