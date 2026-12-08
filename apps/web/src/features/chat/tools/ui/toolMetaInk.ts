import { type ToolMetaTone } from "@/features/agent/public/messagePresentation";
import { vocab } from "@flame/ui";
export const toolMetaInk = {
  card: { muted: vocab.muted, danger: vocab.danger },
  member: { muted: vocab.faint, danger: vocab.danger },
} as const satisfies Record<"card" | "member", Record<ToolMetaTone, unknown>>;
