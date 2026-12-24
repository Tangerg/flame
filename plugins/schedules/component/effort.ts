import type { Translate } from "@flame/component-sdk";

const NAMED = ["none", "minimal", "low", "medium", "high", "xhigh", "max"];

/** Providers define the efforts, so one without a name of ours keeps its own. */
export const effortName = (effort: string, t: Translate) =>
  NAMED.includes(effort) ? t(`effort.${effort}`) : effort;
