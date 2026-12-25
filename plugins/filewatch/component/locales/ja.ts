export const ja = {
  title: "ファイルの監視",
  "read.failed": "ファイルの監視を読み込めませんでした",
  "empty.title": "監視中のファイルはありません",
  "empty.sub":
    "指定したファイルが変更されると、このセッションで指示が実行されます。",
  "empty.noSession":
    "ワークスペースのあるセッションを開いてから、ここで設定してください。",
  follow: "ファイルを監視",
  stop: "停止",
  "state.applying": "適用中…",
  "state.watching": "監視中",
  inactive:
    "バックグラウンド処理が動いていないため、変更は処理されません。設定でこのプラグインを確認してください。",
  failed: "監視が中断しました",
  rearm: "監視を再開",
  waiting: "未処理の変更があります。自動的に再試行します",
  paths: "パス",
  instructions: "指示",
  session: "セッション",
  folder: "フォルダー",
  rule: "ルール",
  "session.current": "このセッション",
  "session.deleted": "セッションは削除されました",
  "session.new": "変更のたびに新しいセッション",
  "editor.title": "{{title}} を編集",
  "editor.name": "名前",
  "editor.paths.hint":
    "1 行に 1 つ、{{folder}} からの相対パスで入力します。フォルダーは直下の項目だけが対象です。",
  "editor.paths.outside": "{{path}} は {{folder}} の外にあります。",
  "editor.paths.many":
    "パスは最大 {{limit}} 件です。現在 {{entered}} 件あります。",
  "editor.instructions.hint": "変更のたびに、このセッションで実行されます。",
  "editor.start": "監視を開始",
  "stop.title": "「{{title}}」を停止しますか？",
  "stop.description":
    "ルールは削除され、以降の変更は処理されません。開始済みの作業は続行され、記録も残ります。",
  "conflict.edit":
    "編集中にこのルールが変更されました。もう一度保存すると、その変更は上書きされます。",
  "conflict.stop":
    "開いた後にこのルールが変更されました。もう一度確認すると停止します。",
  "conflict.rule":
    "このルールはその間に変更されました。最新の内容を表示しています。",
  "said.saved": "保存しました。",
  "said.stopped": "監視を停止しました。",
  "history.paths_other": "{{path}} ほか {{count}} 件",
  "history.resync": "すべてのパスを再確認",
  "history.resync.sub": "どのファイルが変更されたか特定できませんでした。",
  "history.unread": "作業の状態を読み込めませんでした",
  "history.earlier": "以前の記録を表示",
  "run.pending": "開始待ち",
  "run.running": "実行中",
  "run.waiting": "入力待ち",
  "run.failed": "失敗",
  "run.timedOut": "タイムアウト",
  "run.canceled": "キャンセル済み",
  "run.lost": "復旧不可",
  "run.deleted": "削除済み",
  "run.refused": "開始されませんでした",
  "rpcError.target_workspace":
    "セッションは現在、別のフォルダーを使っています。",
  "rpcError.target_project":
    "セッションは現在、別のプロジェクトに属しています。",
} as const;
