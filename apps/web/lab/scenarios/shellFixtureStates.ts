export const VISUAL_WORK_INDEX_SCENARIOS = [
  { id: "populated", title: { en: "In use", "zh-CN": "使用中" } },
  { id: "empty", title: { en: "Empty", "zh-CN": "空" } },
  { id: "loading", title: { en: "Loading", "zh-CN": "加载中" } },
  { id: "error", title: { en: "Failed to load", "zh-CN": "加载失败" } },
] as const;

export type VisualWorkIndexState = (typeof VISUAL_WORK_INDEX_SCENARIOS)[number]["id"];

export function isVisualWorkIndexState(value: string | null): value is VisualWorkIndexState {
  return VISUAL_WORK_INDEX_SCENARIOS.some(({ id }) => id === value);
}

const VISUAL_SHELL_OVERLAYS = ["search", "commands", "import"] as const;

export type VisualShellOverlay = (typeof VISUAL_SHELL_OVERLAYS)[number];

export function isVisualShellOverlay(value: string | null): value is VisualShellOverlay {
  return VISUAL_SHELL_OVERLAYS.includes(value as VisualShellOverlay);
}

const VISUAL_MESSAGE_SEARCHES = ["incomplete", "failed"] as const;

export type VisualMessageSearch = (typeof VISUAL_MESSAGE_SEARCHES)[number];

export const isVisualMessageSearch = (value: string | null): value is VisualMessageSearch =>
  VISUAL_MESSAGE_SEARCHES.includes(value as VisualMessageSearch);
