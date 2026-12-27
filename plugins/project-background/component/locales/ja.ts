export const ja = {
  title: "バックグラウンド作業",
  "project.none": "プロジェクトからバックグラウンド作業を開いてください",
  "read.failed": "バックグラウンド作業を読み込めませんでした",
  changed:
    "この設定は別の場所で変更されたばかりです。最新の内容を表示しています。",
  allow: "バックグラウンドでの実行を許可",
  "allow.hint":
    "スケジュールやファイルの監視などのプラグインが、このプロジェクトで自動的に実行を開始できます。",
  "allow.paused":
    "新しい実行は、再び許可するまで待機します。開始済みの実行は続きます。",
  "limits.active": "同時実行",
  "limits.daily": "1 日あたり",
  "limits.resets": "{{time}} に再計算",
  "limits.reached": "上限に達しました",
  "limits.change": "上限を変更",
  "limits.description": "上限に達すると、新しい実行は順番を待ちます。",
  "limits.most": "最大 {{most}}",
  "limits.active.fewer": "同時実行数の上限を下げる",
  "limits.active.more": "同時実行数の上限を上げる",
  "limits.daily.fewer": "1 日の実行数の上限を下げる",
  "limits.daily.more": "1 日の実行数の上限を上げる",
  "limits.changed":
    "編集中に上限が別の場所で変更されました。もう一度保存すると、その変更は上書きされます。",
  "limits.saved": "上限を保存しました。",
  runs: "バックグラウンドの実行",
  "runs.empty": "バックグラウンドの実行はまだありません",
  "runs.emptyHint":
    "スケジュールとファイルの監視がこのプロジェクトで開始した実行がここに並びます。",
  "event.schedule": "スケジュール",
  "event.filewatch": "ファイルの監視",
  "run.running": "実行中",
  "run.waiting": "入力待ち",
  "run.failed": "失敗",
  "run.timedOut": "タイムアウト",
  "run.canceled": "キャンセル済み",
  "run.lost": "復旧不可",
} as const;
