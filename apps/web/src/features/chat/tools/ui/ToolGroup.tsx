import type { Request } from "@flame/runtime-client/wire";
import { ActivityLine } from "@flame/ui";
import { useLayoutEffect } from "react";
import { useUnanswered } from "@/features/agent/public/hitl";
import { activityStatus, summarizeActivity } from "@/features/agent/public/messagePresentation";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { toolGroupIconFor } from "@/features/agent/public/toolIcon";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { useLiveHeading } from "./liveHeading";
import { ThinkingLine } from "./ThinkingLine";
import { ToolCard } from "./ToolCard";
import { ToolStatusMarks } from "./ToolRowParts";
import { useLiveStep } from "./useLiveStep";

interface Props {
  tools: readonly ToolCall[];
  awaiting: ReadonlyMap<string, Request>;
  /** Since when the Run is at work here without a step to show for it. */
  restingSince?: number;
  quoteToolId?: string;
  expandedIds: ReadonlySet<string>;
  onExpandedChange: (id: string, expanded: boolean) => void;
}

/** Calls in a row on one line: the step they are at, and what they did once that is over. */
export function ToolGroup({
  tools,
  awaiting,
  restingSince: restedSince,
  quoteToolId,
  expandedIds,
  onExpandedChange,
}: Props) {
  const t = useT();
  // Out of reach, nobody can tell whether the model is at the next step.
  const restingSince = useRuntimeAway() ? undefined : restedSince;
  const asked = useUnanswered(tools.flatMap(({ id }) => awaiting.get(id) ?? []));
  const live = useLiveStep(tools, asked, restingSince);
  const liveHeading = useLiveHeading(live, awaiting);
  const [first] = tools;
  const isSingle = tools.length === 1;
  const id = `${first?.id}:steps`;
  const revealing = !isSingle && tools.some((tool) => tool.id === quoteToolId);
  useLayoutEffect(() => {
    if (revealing) onExpandedChange(id, true);
  }, [revealing, id, onExpandedChange]);

  const card = (tool: ToolCall, at?: typeof live) => (
    <ToolCard
      key={tool.id}
      tool={tool}
      live={at}
      awaiting={awaiting}
      expanded={expandedIds.has(tool.id)}
      onExpandedChange={(expanded) => onExpandedChange(tool.id, expanded)}
    />
  );
  if (isSingle) return card(first!, live);

  const open = revealing || expandedIds.has(id);
  // Its open steps tell for themselves how they stand.
  const heading = (!open && liveHeading) || {
    icon: iconGlyph(toolGroupIconFor(tools)),
    label: summarizeActivity(t, tools),
    status: !open && <ToolStatusMarks status={activityStatus(tools)} />,
  };
  return (
    <ActivityLine
      {...heading}
      open={open}
      onOpenChange={(expanded) => onExpandedChange(id, expanded)}
    >
      {tools.map((tool) => card(tool))}
      {restingSince !== undefined && <ThinkingLine since={restingSince} />}
    </ActivityLine>
  );
}
