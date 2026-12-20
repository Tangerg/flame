import type { en } from "./en";

export const ja = {
  previousPage: "前のページ",
  nextPage: "次のページ",
  title: "バックグラウンド作業",
  loading: "読み込み中…",
  settings: "バックグラウンド設定",
  usage:
    "実行中 {{active}} / {{maxActive}} · 今日の受付 {{daily}} / {{maxDaily}}（UTC）",
  paused: "新しい実行は一時停止中です。",
  pause: "新しい実行を一時停止",
  maxActive: "同時実行数",
  maxDaily: "1 日の受付上限",
  cancel: "キャンセル",
  save: "保存",
  project: "プロジェクト ID {{id}}",
  loadFailed: "バックグラウンド作業を読み込めませんでした。",
  chooseProject: "プロジェクトからバックグラウンド作業を開いてください。",
  refresh: "更新",
  recover: "元の保存結果を確認",
  recent: "最近の実行",
  saveFailed: "バックグラウンド設定を保存できませんでした。",
  sessionUnavailable: "元の会話は利用できません。",
} satisfies Record<keyof typeof en, string>;
