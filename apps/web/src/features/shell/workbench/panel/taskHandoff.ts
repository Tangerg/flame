import { writtenText } from "@/features/agent/public/contentBlock";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { changedFiles } from "@/features/agent/public/messagePresentation";
import type { CurrentRootMaterial } from "@/features/agent/public/run";
import type { AgentSessionSummary } from "@/features/agent/public/session";
import type { AgentPlan, ToolCall } from "@/features/agent/public/sessionView";
import { type Locale, type Translate, localeToBcp47 } from "@/lib/i18n/index";
import { transcriptSourceHref } from "@/ui/agent/transcript-source";

interface TaskHandoff {
  session: AgentSessionSummary;
  run: CurrentRootMaterial;
  rows: readonly TranscriptRow[];
  hasEarlier: boolean;
  goal?: string;
  plan?: AgentPlan | null;
  pending: readonly string[];
  pendingUnavailable: boolean;
  cached: boolean;
  outputs: readonly { tool: ToolCall; title: string }[];
}

function singleLine(text: string): string {
  return text.replace(/\s+/gu, " ").trim();
}

function excerpt(text: string): string {
  const characters = Array.from(singleLine(text));
  return characters.length <= 360 ? characters.join("") : `${characters.slice(0, 360).join("")}…`;
}

export function formatTaskHandoff(
  {
    session,
    run,
    rows,
    hasEarlier,
    goal,
    plan,
    pending,
    pendingUnavailable,
    cached,
    outputs,
  }: TaskHandoff,
  t: Translate,
  locale: Locale,
  copiedAt: Date,
): string {
  const language = localeToBcp47(locale);
  const date = new Intl.DateTimeFormat(language, {
    dateStyle: "medium",
    timeStyle: "medium",
  });
  const offset = new Intl.DateTimeFormat(language, { timeZoneName: "shortOffset" });
  const formatTime = (instant: Date | number) => {
    // Keep the offset legible in locales that place it directly before the clock.
    const zone = offset.formatToParts(instant).find(({ type }) => type === "timeZoneName");
    return zone ? `${date.format(instant)} (${zone.value})` : date.format(instant);
  };
  const lines = [
    t("taskOverview.handoff.title", { title: singleLine(session.title) }),
    t("taskOverview.handoff.copiedAt", { time: formatTime(copiedAt) }),
  ];
  if (cached) lines.push(t("taskOverview.handoff.cached"));
  if (session.workspace.path) {
    lines.push(`${t("session.environment.directory")} · ${session.workspace.path}`);
  }

  const section = (title: string, items: readonly string[]) => {
    if (items.length) lines.push("", title, ...items.map((item) => `- ${singleLine(item)}`));
  };
  section(
    t("workIndex.section.pending"),
    pendingUnavailable ? [...pending, t("taskOverview.handoff.pendingUnknown")] : pending,
  );
  section(t("goal.edit.label"), goal ? [goal] : []);
  section(t("taskOverview.plan"), [
    ...(plan?.steps.length
      ? [t("taskOverview.handoff.planVersion", { revision: plan.version })]
      : []),
    ...(plan?.steps.map(
      (step) => `${t(`taskOverview.step.${step.status}`)} · ${step.description}`,
    ) ?? []),
  ]);

  if (!run.runId || run.status === "idle") return lines.join("\n");
  const status =
    run.outcome?.type === "canceled"
      ? "canceled"
      : run.outcome && run.outcome.type !== "completed"
        ? "error"
        : run.status;
  const timestamp = run.finishedAt ? Date.parse(run.finishedAt) : run.startedAt;
  const runLabel = t("taskOverview.handoff.latestRun", {
    status: t(`agent.runTree.status.${status}`),
  });
  lines.push(
    "",
    timestamp !== null && Number.isFinite(timestamp)
      ? `${runLabel} · ${formatTime(timestamp)}`
      : runLabel,
  );

  const turn = rows.filter(
    ({ runOwner }) => runOwner.kind === "owned" && runOwner.runId === run.runId,
  );
  const opening = turn.find(
    ({ message }) => message.role === "user" && message.inputOrigin === "opening",
  );
  if (hasEarlier && !opening) lines.push(t("taskOverview.handoff.loadedRun"));
  const reply = turn.findLast(
    ({ message }) => message.role === "assistant" && message.phase === "final",
  );
  const request = opening?.message.blocks.map(writtenText).find((text) => text?.trim());
  if (opening && request) {
    const source = transcriptSourceHref({
      kind: "message",
      sessionId: session.id,
      itemId: opening.message.id,
    });
    lines.push(`${t("taskOverview.handoff.request")} · ${excerpt(request)}`, `<${source}>`);
  }
  const answer = reply?.message.blocks.find(
    (block) => block.kind === "text" && block.status === "complete" && block.text.trim(),
  );
  if (answer?.kind === "text" && answer.status === "complete") {
    lines.push(`${t("taskOverview.handoff.reply")} · ${excerpt(answer.text)}`);
    if (answer.itemId) {
      lines.push(
        `<${transcriptSourceHref({ kind: "message", sessionId: session.id, itemId: answer.itemId })}>`,
      );
    }
  }

  const tools = new Set<string>();
  const files = new Map<string, ToolCall>();
  for (const { facts } of turn) {
    for (const tool of Object.values(facts.toolCalls)) {
      if (tools.has(tool.id) || tool.status !== "ok") continue;
      tools.add(tool.id);
      for (const { path } of changedFiles(tool, session.workspace.path)) {
        files.set(path, tool);
      }
    }
  }
  const toolSource = (tool: ToolCall) =>
    transcriptSourceHref({
      kind: "tool",
      sessionId: session.id,
      itemId: tool.id,
      childRunId: tool.runId === run.runId ? undefined : tool.runId,
    });
  section(
    t("taskOverview.results"),
    outputs
      .filter(({ tool }) => tools.has(tool.id))
      .map(({ tool, title }) => `${title} · <${toolSource(tool)}>`),
  );
  section(
    t("taskOverview.handoff.files"),
    [...files].map(([path, tool]) => `${path} · <${toolSource(tool)}>`),
  );
  return lines.join("\n");
}
