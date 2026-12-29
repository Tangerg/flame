import { ActivityGroup } from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { settledApprovalFocus } from "@/ui/agent/transcript-source";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { toolGroupIconFor } from "@/features/agent/public/toolIcon";
import {
  activityStatus,
  toolGroupNeedsAttention,
  summarizeActivity,
} from "@/features/agent/public/messagePresentation";
import { useT } from "@/lib/i18n/index";
import { ToolCard } from "@/features/chat/tools/ui/ToolCard";
import { ToolStatusMarks } from "@/features/chat/tools/ui/ToolRowParts";
import { useAppearance } from "@/features/theme/public/appearance";

interface ToolGroupRowsProps {
  tools: ToolCall[];
  expandedIds: Set<string>;
  onExpandedChange: (id: string, expanded: boolean) => void;
}

interface Props extends ToolGroupRowsProps {
  superseded?: boolean;
  quoteToolId?: string;
}

export function foldedApprovals(tools: readonly ToolCall[], summary: string) {
  return settledApprovalFocus(
    tools.filter((tool) => tool.approvalDecision).map((tool) => tool.id),
    summary,
  );
}

export function ToolGroup({
  tools,
  expandedIds,
  onExpandedChange,
  superseded,
  quoteToolId,
}: Props) {
  const t = useT();
  const showSteps = useAppearance((s) => s.showActivitySteps);
  const summary = summarizeActivity(t, tools);
  const revealing = quoteToolId !== undefined && tools.some((tool) => tool.id === quoteToolId);
  return (
    <ActivityGroup
      icon={iconGlyph(toolGroupIconFor(tools))}
      label={summary}
      closedProps={foldedApprovals(tools, summary)}
      status={<ToolStatusMarks status={activityStatus(tools)} />}
      autoOpen={showSteps || (!superseded && toolGroupNeedsAttention(tools))}
      reveal={revealing}
    >
      <ToolGroupRows tools={tools} expandedIds={expandedIds} onExpandedChange={onExpandedChange} />
    </ActivityGroup>
  );
}

export function ToolGroupRows({ tools, expandedIds, onExpandedChange }: ToolGroupRowsProps) {
  return tools.map((tool) => (
    <ToolCard
      key={tool.id}
      tool={tool}
      expanded={expandedIds.has(tool.id)}
      onExpandedChange={(expanded) => onExpandedChange(tool.id, expanded)}
    />
  ));
}
