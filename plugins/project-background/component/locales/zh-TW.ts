import type { en } from "./en";

export const zhTW = {
  title: "背景工作",
  loading: "正在載入…",
  settings: "背景設定",
  usage:
    "執行中 {{active}} / {{maxActive}} · 今日已接受 {{daily}} / {{maxDaily}}（UTC）",
  paused: "已暫停接受新的背景執行。",
  pause: "暫停新的背景執行",
  maxActive: "同時執行數",
  maxDaily: "每日執行上限",
  project: "專案 ID {{id}}",
  loadFailed: "無法載入背景工作。",
  chooseProject: "請從專案中開啟背景工作。",
  recover: "找回原始儲存結果",
  recent: "近期執行",
  saveFailed: "無法儲存背景設定。",
} satisfies Record<keyof typeof en, string>;
