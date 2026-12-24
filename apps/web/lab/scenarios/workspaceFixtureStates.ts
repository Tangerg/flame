export const VISUAL_DOCK_WIDTH_RATIO = 0.5;

export const VISUAL_REVIEW_DOCK_WIDTH_RATIO = 0.36;

export const VISUAL_SETTINGS_PANES = [
  "appearance",
  "brand",
  "providers",
  "approvals",
  "mcp-servers",
  "hooks",
  "plugins",
  "connection",
  "shortcuts",
] as const;

export type VisualSettingsPane = (typeof VISUAL_SETTINGS_PANES)[number];

export function isVisualSettingsPane(value: string | null): value is VisualSettingsPane {
  return VISUAL_SETTINGS_PANES.includes(value as VisualSettingsPane);
}

export const VISUAL_DIRECTORY_PATH = "apps";
export const VISUAL_DIRECTORY_CHANGED_EVENT = "flame:visual-directory-changed";
const VISUAL_DIRECTORY_STATES = [
  "loading",
  "error",
  "empty",
  "refresh-error",
  "paged",
  "budget",
] as const;
export type VisualDirectoryState = (typeof VISUAL_DIRECTORY_STATES)[number];

export function isVisualDirectoryState(value: string | null): value is VisualDirectoryState {
  return VISUAL_DIRECTORY_STATES.includes(value as VisualDirectoryState);
}

export const VISUAL_WORKSPACE_SCENARIOS = [
  { id: "dock-light", title: { en: "Files workspace", "zh-CN": "文件工作区" } },
  { id: "dock-review", title: { en: "Diff review", "zh-CN": "差异审阅" } },
  { id: "dock-diff-evidence", title: { en: "Diff · source evidence", "zh-CN": "差异 · 原文边界" } },
  { id: "dock-diff-conflict", title: { en: "Diff · merge conflict", "zh-CN": "差异 · 合并冲突" } },
  { id: "dock-diff-large", title: { en: "Diff · row budget", "zh-CN": "差异 · 行数上限" } },
  { id: "dock-trajectory", title: { en: "Session trajectory", "zh-CN": "会话轨迹" } },
  { id: "dock-runs", title: { en: "Run tree", "zh-CN": "运行树" } },
  { id: "dock-subagents", title: { en: "Subagents", "zh-CN": "子代理" } },
  { id: "dock-diagnostics", title: { en: "Diagnostics", "zh-CN": "诊断" } },
  {
    id: "dock-diagnostics-recorded",
    title: { en: "Diagnostics · recorded", "zh-CN": "诊断 · 已记录" },
  },
  { id: "dock-files", title: { en: "Files", "zh-CN": "文件" } },
  { id: "dock-skills", title: { en: "Skills", "zh-CN": "技能" } },
  { id: "dock-skills-catalog", title: { en: "Skills · catalog", "zh-CN": "技能 · 目录" } },
  { id: "dock-agent-memory", title: { en: "Agent memory", "zh-CN": "智能体记忆" } },
  {
    id: "dock-agent-memory-recorded",
    title: {
      en: "Agent memory · long records",
      "zh-CN": "智能体记忆 · 长记录",
    },
  },
  { id: "dock-schedules", title: { en: "Schedules", "zh-CN": "计划任务" } },
  {
    id: "dock-schedules-models",
    title: { en: "Schedules · model choices", "zh-CN": "计划任务 · 模型选择" },
  },
  { id: "dock-file-watch", title: { en: "File watch", "zh-CN": "文件跟进" } },
  { id: "dock-worktrees", title: { en: "Task worktrees", "zh-CN": "任务工作树" } },
  { id: "dock-usage", title: { en: "Usage", "zh-CN": "用量" } },
  { id: "dock-usage-reports", title: { en: "Saved usage reports", "zh-CN": "已保存的用量报告" } },
  { id: "dock-feature-off", title: { en: "Features off", "zh-CN": "功能已关闭" } },
  { id: "dock-file", title: { en: "File viewer", "zh-CN": "文件阅读" } },
  { id: "dock-file-error", title: { en: "File read failure", "zh-CN": "文件读取失败" } },
  { id: "dock-file-unsupported", title: { en: "Unsupported file", "zh-CN": "不支持的文件" } },
  { id: "dock-empty", title: { en: "Diff · empty", "zh-CN": "差异 · 空状态" } },
  { id: "dock-launcher", title: { en: "Empty Dock", "zh-CN": "空面板" } },
  { id: "dock-loading", title: { en: "Diff · loading", "zh-CN": "差异 · 加载中" } },
  { id: "dock-error", title: { en: "Diff · error", "zh-CN": "差异 · 加载失败" } },
  { id: "full-view", title: { en: "Full view", "zh-CN": "全宽阅读" } },
  { id: "settings", title: { en: "Settings", "zh-CN": "设置" } },
] as const;

export type VisualWorkspaceState = (typeof VISUAL_WORKSPACE_SCENARIOS)[number]["id"];

export function isVisualWorkspaceState(value: string | null): value is VisualWorkspaceState {
  return VISUAL_WORKSPACE_SCENARIOS.some(({ id }) => id === value);
}

export const DOCK_VIEW_BY_STATE: Partial<Record<VisualWorkspaceState, string>> = {
  "dock-light": "file",
  "dock-review": "package:visual:diff",
  "dock-diff-evidence": "package:visual:diff",
  "dock-diff-conflict": "package:visual:diff",
  "dock-diff-large": "package:visual:diff",
  "dock-empty": "package:visual:diff",
  "dock-loading": "package:visual:diff",
  "dock-error": "package:visual:diff",
  "dock-trajectory": "package:visual:trajectory",
  "dock-runs": "package:visual:trajectory",
  "dock-subagents": "subagents",
  "dock-diagnostics": "package:visual:diagnostics",
  "dock-diagnostics-recorded": "package:visual:diagnostics",
  "dock-files": "package:visual:files",
  "dock-skills": "package:visual:skills",
  "dock-skills-catalog": "package:visual:skills",
  "dock-agent-memory": "package:visual:memory",
  "dock-agent-memory-recorded": "package:visual:memory",
  "dock-schedules": "package:visual:schedules",
  "dock-schedules-models": "package:visual:schedules",
  "dock-file-watch": "package:visual:filewatch",
  "dock-worktrees": "package:visual:tasks",
  "dock-usage": "package:visual:usage",
  "dock-usage-reports": "package:visual:usage-reports",
  "dock-feature-off": "package:visual:skills",
  "dock-file": "file",
  "dock-file-error": "file",
  "dock-file-unsupported": "file",
};
