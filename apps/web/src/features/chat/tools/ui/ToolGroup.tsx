import * as stylex from "@stylexjs/stylex";
import { type ComponentPropsWithoutRef, useLayoutEffect, useState } from "react";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { toolGroupIconFor } from "@/features/agent/public/toolIcon";
import { toolActivityStatus } from "@/features/agent/public/messagePresentation";
import { activityLine, AgentActivityDisclosure } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import {
  toolGroupModel,
  type ToolGroupPinnedState,
} from "@/features/chat/tools/application/toolGroupModel";
import { ToolGroupMember } from "@/features/chat/tools/ui/ToolGroupMember";
import { ToolActivitySummary } from "@/features/chat/tools/ui/ToolActivitySummary";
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

export function ToolGroup({ tools, expandedIds, onExpandedChange, superseded, quoteToolId }: Props) {
  const [pinned, setPinned] = useState<ToolGroupPinnedState>(null);
  const t = useT();
  const showActivitySteps = useAppearance((s) => s.showActivitySteps);
  const revealing = quoteToolId !== undefined && tools.some((tool) => tool.id === quoteToolId);
  useLayoutEffect(() => {
    if (revealing) setPinned(true);
  }, [revealing]);
  const expanded = pinned ?? (showActivitySteps ? true : null);
  const model = toolGroupModel(t, tools, revealing || expanded, superseded);
  const status = model.expanded ? null : toolActivityStatus(tools);

  return (
    <AgentActivityDisclosure
      icon={toolGroupIconFor(tools)}
      shell="line"
      contentInset="rows"
      contentClassName={stylex.props(activityLine.group).className}
      label={<ToolActivitySummary label={model.summary} status={status} />}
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
        <ToolGroupMember
          key={tool.id}
          tool={tool}
          expanded={expandedIds.has(tool.id)}
          onExpandedChange={(expanded) => onExpandedChange(tool.id, expanded)}
        />
      ))}
    </div>
  );
}
