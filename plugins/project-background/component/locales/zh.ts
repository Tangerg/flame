import type { en } from "./en";

export const zh = {
  previousPage: "上一页",
  nextPage: "下一页",
  title: "后台工作",
  loading: "正在加载…",
  settings: "后台设置",
  usage:
    "运行中 {{active}} / {{maxActive}} · 今日已接单 {{daily}} / {{maxDaily}}（UTC）",
  paused: "已暂停接收新的后台运行。",
  pause: "暂停新的后台运行",
  maxActive: "并发运行数",
  maxDaily: "每日接单上限",
  cancel: "取消",
  save: "保存",
  project: "项目 ID {{id}}",
  loadFailed: "无法加载后台工作。",
  chooseProject: "请从项目中打开后台工作。",
  refresh: "刷新",
  recover: "找回原保存结果",
  recent: "近期运行",
  saveFailed: "无法保存后台设置。",
  sessionUnavailable: "原会话已不可用。",
} satisfies Record<keyof typeof en, string>;
