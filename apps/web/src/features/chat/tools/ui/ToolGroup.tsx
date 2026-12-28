import * as stylex from "@stylexjs/stylex";
import { type ComponentPropsWithoutRef, useLayoutEffect, useState } from "react";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { toolGroupIconFor } from "@/features/agent/public/toolIcon";
import { activityStatus } from "@/features/agent/public/messagePresentation";
import { activityLine, AgentActivityDisclosure, settledApprovalFocus } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import {
  toolGroupModel,
  type ToolGroupPinnedState,
} from "@/features/chat/tools/application/toolGroupModel";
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
  const [pinned, setPinned] = useState<ToolGroupPinnedState>(null);
  const t = useT();
  const showActivitySteps = useAppearance((s) => s.showActivitySteps);
  const revealing = quoteToolId !== undefined && tools.some((tool) => tool.id === quoteToolId);
  useLayoutEffect(() => {
    if (revealing) setPinned(true);
  }, [revealing]);
  const expanded = pinned ?? (showActivitySteps ? true : null);
  const model = toolGroupModel(t, tools, revealing || expanded, superseded);

  return (
    <AgentActivityDisclosure
      {...(!model.expanded && foldedApprovals(tools, model.summary))}
      icon={toolGroupIconFor(tools)}
      shell="line"
      contentInset="rows"
      contentClassName={stylex.props(activityLine.group).className}
      label={model.summary}
      fullText={model.summary}
      trailing={model.expanded ? undefined : <ToolStatusMarks status={activityStatus(tools)} />}
      open={model.expanded}
      onOpenChange={setPinned}
    >
      {/* Focus inside the rows is explicit engagement: pinning keeps settling
          calls from collapsing the body out from under the user's focus. */}
      <ToolGroupRows
        tools={tools}
        expandedIds={expandedIds}
        onExpandedChange={onExpandedChange}
        onFocusCapture={() => setPinned(model.expanded)}
      />
    </AgentActivityDisclosure>
  );
}

export function ToolGroupRows({
  tools,
  expandedIds,
  onExpandedChange,
  onFocusCapture,
}: ToolGroupRowsProps & Pick<ComponentPropsWithoutRef<"div">, "onFocusCapture">) {
  return (
    <div onFocusCapture={onFocusCapture}>
      {tools.map((tool) => (
        <ToolCard
          key={tool.id}
          tool={tool}
          expanded={expandedIds.has(tool.id)}
          onExpandedChange={(expanded) => onExpandedChange(tool.id, expanded)}
        />
      ))}
    </div>
  );
}
