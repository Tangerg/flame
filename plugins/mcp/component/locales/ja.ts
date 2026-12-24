export const ja: Record<string, string> = {
  title: "MCP サーバー",
  "mcp.search": "サーバーを検索",
  "mcp.search.none": "一致するサーバーはありません",
  "mcp.empty": "MCP サーバーはまだありません",
  "mcp.error.load": "サーバーを読み込めませんでした",
  "mcp.group.user": "追加したサーバー",
  "mcp.group.installation": "プラグインのサーバー",
  "mcp.add": "サーバーを追加",
  "mcp.add.more": "ほかの追加方法",
  "mcp.edit": "「{{server}}」を編集",
  "mcp.actions": "{{server}} のその他の操作",
  "mcp.enable.aria": "{{server}} を有効化",
  "mcp.reconnect": "再接続",
  "mcp.said.added": "サーバーを追加しました。",
  "mcp.said.saved": "サーバーを保存しました。",
  "mcp.said.deleted": "サーバーを削除しました。",
  "mcp.toolCount_other": "{{count}} 個のツール",
  "mcp.status.connecting": "接続中…",
  "mcp.status.disconnected": "未接続",
  "mcp.signIn": "サインイン",
  "mcp.signIn.continue": "ブラウザーでサインインを完了してください。",
  "mcp.signIn.open": "サインインページを開く",
  "mcp.refused.changed":
    "このサーバーはその間に変更されました。最新の内容を確認して、もう一度お試しください。",
  "mcp.tools.label": "{{server}} のツール",
  "mcp.tools.name": "ツール",
  "mcp.tools.enabled": "有効",
  "mcp.tools.enable.aria": "{{tool}} を有効化",
  "mcp.tools.autoApprove": "自動承認",
  "mcp.tools.autoApprove.aria": "{{tool}} を自動承認",
  "mcp.tools.unavailable": "現在利用できません",
  "mcp.tools.nameConflict":
    "{{name}} として利用できます。短い名前は {{sources}} でも使われています。",
  "mcp.tools.empty": "このサーバーはツールを提供していません。",
  "mcp.tools.afterConnect": "接続すると、提供するツールがここに表示されます。",
  "mcp.error.loadTools": "ツールを読み込めませんでした",
  "mcp.error.loadAutoApproveRules": "自動承認ルールを読み込めませんでした",
  "mcp.form.name": "名前",
  "mcp.form.name.missing": "名前を入力してください。",
  "mcp.form.name.invalid":
    "英小文字、数字、ドット、アンダースコア、ハイフンを 32 文字以内で使い、先頭は英字か数字にしてください。",
  "mcp.form.transport": "接続方法",
  "mcp.transport.http": "HTTP",
  "mcp.transport.stdio": "ローカルプログラム",
  "mcp.form.url": "URL",
  "mcp.form.url.missing":
    "http:// または https:// で始まるアドレスを入力してください。",
  "mcp.form.authorization": "Authorization ヘッダー",
  "mcp.form.authorization.retargeted":
    "URL が変わりました。値を入力し直すか、保存済みの値を削除してください。",
  "mcp.form.headers": "その他のリクエストヘッダー",
  "mcp.form.headers.add": "ヘッダーを追加",
  "mcp.form.headers.missing": "ヘッダーごとに名前を入力してください。",
  "mcp.form.headers.invalid":
    "ヘッダー名は重複できません。Authorization は上の欄に入力してください。",
  "mcp.form.headers.retargeted":
    "URL が変わりました。これらの値を入力し直すか、削除してください。",
  "mcp.form.secret.stored": "保存済み（空欄なら変更しません）",
  "mcp.form.secret.removed": "保存すると削除されます",
  "mcp.form.secret.keep": "残す",
  "mcp.form.secret.remove": "削除",
  "mcp.form.rows.name": "名前",
  "mcp.form.rows.value": "値",
  "mcp.form.rows.remove": "行を削除",
  "mcp.form.launch": "起動設定",
  "mcp.form.launch.hidden":
    "保存済みの引数と変数は再表示されません。変更するには入力し直してください。",
  "mcp.form.launch.replaced": "保存すると、以下の内容に置き換わります。",
  "mcp.form.launch.change": "変更",
  "mcp.form.launch.keep": "元の設定を残す",
  "mcp.form.executable": "プログラム",
  "mcp.form.executable.choose": "プログラムを選択",
  "mcp.form.executable.none":
    "Runtime の設定で有効になっているプログラムがありません。",
  "mcp.form.executable.missing": "プログラムを選択してください。",
  "mcp.form.workspace": "フォルダー",
  "mcp.form.workspace.default": "指定しない",
  "mcp.form.args": "引数",
  "mcp.form.args.add": "引数を追加",
  "mcp.form.args.value": "引数",
  "mcp.form.environment": "環境変数",
  "mcp.form.environment.add": "変数を追加",
  "mcp.form.environment.missing": "変数ごとに名前を入力してください。",
  "mcp.form.environment.invalid":
    "環境変数ごとに異なる名前を入力してください。",
  "mcp.form.environment.retargeted":
    "起動設定が変わるため、これらの値を入力し直すか、削除してください。",
  "mcp.form.description": "説明",
  "mcp.form.handshakeMs": "接続タイムアウト（秒）",
  "mcp.form.handshakeMs.missing": "秒数を入力してください。",
  "mcp.form.handshakeMs.decrease": "タイムアウトを短く",
  "mcp.form.handshakeMs.increase": "タイムアウトを長く",
  "mcp.test": "接続をテスト",
  "mcp.test.needsSaved":
    "保存済みの値は読み戻せないため、保存前にはテストできません。保存すると自動的に再接続します。",
  "mcp.connectionOk": "接続は正常です",
  "mcp.testOutcome.timedOut":
    "接続テストがタイムアウトしました。サーバーを確認して、もう一度お試しください。",
  "mcp.testOutcome.failed":
    "サーバーに接続できないか、有効なツール一覧が返されませんでした。設定を確認して再試行してください。",
  "mcp.delete.title": "「{{server}}」を削除しますか？",
  "mcp.delete.body":
    "このサーバーのツールも削除されます。後で再び追加できます。",
  "mcp.import": "JSON からインポート",
  "mcp.import.config": "JSON 設定",
  "mcp.import.confirm": "インポート",
  "mcp.import.ok_other": "{{count}} 個のサーバーをインポートしました",
  "mcp.import.partial_other":
    "{{total}} 件中 {{count}} 件をインポートしました。",
  "mcp.import.invalidJson": "有効な JSON を入力してください。",
  "mcp.import.invalidShape":
    "「mcpServers」オブジェクトを含む有効な MCP 設定を使用してください。",
  "mcp.import.empty":
    "「mcpServers」の下にサーバーを 1 つ以上追加してください。",
  "mcp.import.invalidName":
    "「{{server}}」はサーバー名に使えません。英小文字、数字、ドット、アンダースコア、ハイフンを 32 文字以内で使い、先頭は英字か数字にしてください。",
  "mcp.import.unsupportedTransport":
    "サーバー「{{server}}」の「type」は未対応です。「stdio」か「http」を使ってください。",
  "mcp.import.missingTransport":
    "サーバー「{{server}}」にコマンドまたは URL のどちらか一方だけを指定してください。",
  "mcp.import.missingCommand":
    "サーバー「{{server}}」にコマンドを追加してください。",
  "mcp.import.launch":
    "「{{server}}」のプログラムを選択してください。設定にディレクトリがある場合は、フォルダーも選択してください。",
  "mcp.import.missingUrl": "サーバー「{{server}}」に URL を追加してください。",
  "mcp.import.headerConflict":
    "サーバー「{{server}}」で「{{header}}」が重複しています。宣言を一つにしてください。",
  "mcp.import.invalidTimeout":
    "サーバー「{{server}}」の「timeout」には、0 より大きい整数をミリ秒で指定してください。",
  "mcpStatus.mcp_authorization_required":
    "このサーバーは使う前にサインインが必要です。",
  "mcpStatus.mcp_authorization_failed":
    "サインインが完了しませんでした。もう一度お試しください。",
  "mcpStatus.mcp_dial_failed":
    "このサーバーに接続できません — コマンドか URL を確認して再試行してください。",
  "mcpStatus.mcp_tool_discovery_failed":
    "接続しましたが、このサーバーは使用可能なツール一覧を返しませんでした。サーバーを確認して再試行してください。",
  "mcpStatus.mcp_configuration_failed":
    "このサーバーの設定または保存済みの認証情報を使用できません。設定を確認して再試行してください。",
};
