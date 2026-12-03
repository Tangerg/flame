export type MessageActionMaterialization = "active" | "settled";

export type MessageActionsVisibility = "absent" | "hover" | "pinned";

interface MessageActionsVisibilityInput {
  materialization: MessageActionMaterialization;
  isRunning: boolean;
  isLast: boolean;
}

export function messageActionsVisibility({
  materialization,
  isRunning,
  isLast,
}: MessageActionsVisibilityInput): MessageActionsVisibility {
  if (materialization === "active") return "absent";
  if (isLast && !isRunning) return "pinned";
  return "hover";
}
