export type MessageActionMaterialization = "active" | "settled";

export type MessageActionsVisibility = "absent" | "hover" | "pinned";

interface MessageActionsVisibilityInput {
  materialization: MessageActionMaterialization;
  latestReply: boolean;
}

export function messageActionsVisibility({
  materialization,
  latestReply,
}: MessageActionsVisibilityInput): MessageActionsVisibility {
  if (materialization === "active") return "absent";
  return latestReply ? "pinned" : "hover";
}
