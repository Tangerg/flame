import { type MessageRenderUnit } from "@/features/agent/public/messagePresentation";
type UnitVoice = "process" | "prose" | "panel";

function unitVoice(unit: MessageRenderUnit): UnitVoice {
  if (unit.kind === "wave" || unit.kind === "toolGroup") return "process";
  if (unit.inlineResult) return "panel";
  if (unit.approval) return "panel";
  switch (unit.block.kind) {
    case "text":
      return "prose";
    case "tool":
    case "reasoning":
    case "compaction":
      return "process";
    case "question":
    case "image":
    case "attachment":
    case "restricted":
    case "reference":
      return "panel";
  }
}

type UnitSeam = "tight" | "close" | "apart" | "wide";

const SEAM: Record<UnitVoice, Record<UnitVoice, UnitSeam>> = {
  process: { process: "tight", prose: "close", panel: "apart" },
  prose: { process: "close", prose: "close", panel: "apart" },
  panel: { process: "apart", prose: "wide", panel: "close" },
};

export function unitSeam(
  previous: MessageRenderUnit | undefined,
  unit: MessageRenderUnit,
): UnitSeam | undefined {
  if (!previous) return undefined;
  return SEAM[unitVoice(previous)][unitVoice(unit)];
}
