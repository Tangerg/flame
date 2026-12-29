import type { Translate, MessageKey } from "@/lib/i18n/index";
const PUBLISHED_EFFORT_LABEL: Readonly<Record<string, MessageKey>> = {
  none: "model.effort.none",
  minimal: "model.effort.minimal",
  low: "model.effort.low",
  medium: "model.effort.medium",
  high: "model.effort.high",
  xhigh: "model.effort.xhigh",
  max: "model.effort.max",
};

/**
 * Levels are provider-owned strings; a level outside the common vocabulary is
 * shown exactly as the model publishes it rather than guessed at.
 */
export function reasoningEffortLabel(effort: string, t: Translate): string {
  const key = Object.hasOwn(PUBLISHED_EFFORT_LABEL, effort)
    ? PUBLISHED_EFFORT_LABEL[effort]
    : undefined;
  return key === undefined ? effort : t(key);
}
