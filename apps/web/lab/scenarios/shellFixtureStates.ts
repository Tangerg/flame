export const VISUAL_WORK_INDEX_STATES = ["populated", "empty", "loading", "error"] as const;

export type VisualWorkIndexState = (typeof VISUAL_WORK_INDEX_STATES)[number];

const VISUAL_SHELL_OVERLAYS = ["finder", "commands", "import"] as const;

export type VisualShellOverlay = (typeof VISUAL_SHELL_OVERLAYS)[number];

export function isVisualShellOverlay(value: string | null): value is VisualShellOverlay {
  return VISUAL_SHELL_OVERLAYS.includes(value as VisualShellOverlay);
}

// The finder cannot read its sessions, cannot read them again, or offers one that is gone.
const VISUAL_FINDER_TROUBLES = ["unread", "outdated", "missing"] as const;

export type VisualFinderTrouble = (typeof VISUAL_FINDER_TROUBLES)[number];

export const isVisualFinderTrouble = (value: string | null): value is VisualFinderTrouble =>
  VISUAL_FINDER_TROUBLES.includes(value as VisualFinderTrouble);
