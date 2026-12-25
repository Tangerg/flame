export const ja: Record<string, string> = {
  "event.PreToolUse": "ツールの実行前",
  "event.PreToolUse.matched": "「{{tool}}」の実行前",
  "event.PostToolUse": "ツールの実行後",
  "event.PostToolUse.matched": "「{{tool}}」の実行後",
  "event.UserPromptSubmit": "メッセージの送信時",
  "event.SessionStart": "セッションの開始時",
  "event.PreCompact": "コンテキストの圧縮前",
  "event.Stop": "実行の終了時",
  "event.Notification": "あなたの対応を待つとき",
  inject: "コンテキストに追加",
  required: "失敗したら止める",
  "scope.global": "すべてのフォルダー",
  "scope.repository": "このリポジトリ",
  trust: "このリポジトリのフックを信頼",
  "trust.sub":
    "このコンピューターでコマンドを実行します。先に内容を確認してください。ファイルが変更されると信頼は解除されます。",
  "trust.changed":
    "フックがたった今変更されました。もう一度確認してから決めてください。",
  empty: "フックはまだありません",
  "empty.sub":
    "フックは決まったタイミングであなたのコマンドを実行するか、テキストをコンテキストに追加します。すべてのフォルダーで使うものは ~/.flame/hooks.json に、リポジトリだけで使うものはその中の .flame/hooks.json に書きます。例:",
  example: "フックファイルの例",
  "read.failed": "フックを読み込めませんでした。",
};
