import type { ContentBlock } from "@/features/agent/public/contentBlock";
import type { MessageRenderUnit } from "@/features/agent/public/messagePresentation";

type UnitVoice = "process" | "prose" | "panel";

export function blockVoice({ kind }: ContentBlock, standsOut = false): UnitVoice {
  if (standsOut) return "panel";
  switch (kind) {
    case "text":
      return "prose";
    case "tool":
    case "question":
    case "compaction":
      return "process";
    case "image":
    case "attachment":
    case "restricted":
    case "reference":
      return "panel";
  }
}

export function unitVoice(unit: MessageRenderUnit): UnitVoice {
  return unit.kind === "toolGroup" ? "process" : blockVoice(unit.block, unit.inlineResult);
}

export type UnitSeam = "tight" | "close" | "apart" | "wide";

/** How far the second of two units stands from the first. */
export const SEAM: Record<UnitVoice, Record<UnitVoice, UnitSeam>> = {
  process: { process: "tight", prose: "close", panel: "apart" },
  prose: { process: "close", prose: "close", panel: "apart" },
  panel: { process: "apart", prose: "wide", panel: "close" },
};
