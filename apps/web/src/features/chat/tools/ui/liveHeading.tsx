import type { Request } from "@flame/runtime-client/wire";
import type { ActivityLineProps } from "@flame/ui";
import { toolIntent } from "@/features/agent/public/messagePresentation";
import { toolCallIconFor } from "@/features/agent/public/toolIcon";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { Elapsed } from "@/ui/atoms/index";
import { useToolPathRoot } from "./toolPathRoot";
import { ToolStatusMarks } from "./ToolRowParts";
import type { LiveStep } from "./useLiveStep";

type Heading = Pick<ActivityLineProps, "icon" | "label" | "detail" | "status" | "active">;

/** How a line tells what is going on. */
export function useLiveHeading(
  live: LiveStep | undefined,
  awaiting: ReadonlyMap<string, Request>,
): Heading | undefined {
  const t = useT();
  const root = useToolPathRoot();
  // Out of reach, nobody can tell whether it goes on.
  const active = !useRuntimeAway();
  if (!live) return undefined;
  if (live.kind === "thinking") {
    return {
      icon: iconGlyph("brain"),
      label: t("message.thinking"),
      status: <Elapsed since={live.since} />,
      active,
    };
  }
  const { tool } = live;
  const icon = iconGlyph(toolCallIconFor(tool));
  if (live.kind === "waiting") {
    return {
      icon,
      ...toolIntent(t, tool, root, true),
      status: <ToolStatusMarks awaits={live.request} />,
    };
  }
  const { startedAt, durationMillis } = tool;
  return {
    icon,
    ...toolIntent(t, tool, root, false, true),
    // Until the Runtime has taken the decision, it does not say when the call began.
    status: startedAt !== undefined && !awaiting.has(tool.id) && (
      <Elapsed
        since={startedAt}
        until={durationMillis === undefined ? undefined : startedAt + durationMillis}
      />
    ),
    active,
  };
}
