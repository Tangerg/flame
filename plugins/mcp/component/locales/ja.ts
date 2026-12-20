export const ja: Record<string, string> = {
  "mcp.tools.nameConflict":
    "{{name}} として利用できます。短い名前は {{sources}} でも使われています。",
  "mcp.add": "サーバーを追加",
  "mcp.save": "保存",
  "mcp.saving": "保存中…",
  "mcp.delete": "削除",
  "mcp.delete.title": "このサーバーを削除しますか？",
  "mcp.delete.body":
    "「{{server}}」とそのツールが削除されます。後で再び追加できます。",
  "mcp.test": "接続をテスト",
  "mcp.testing": "接続をテスト中…",
  "mcp.connectionOk": "接続は正常です",
  "mcp.toolCount_other": "{{count}} 個のツール",
  "mcp.empty": "MCP サーバーがありません",
  "mcp.filter": "サーバー名で検索",
  "mcp.filter.clear": "サーバー検索をクリア",
  "mcp.filter.empty": "一致するサーバーがありません",
  "mcp.group.user": "追加したサーバー",
  "mcp.group.plugin": "プラグインのサーバー",
  "mcp.enable.aria": "{{server}} を有効化",
  "mcp.edit": "{{server}} を編集",
  "mcp.transport.stdio": "stdio",
  "mcp.transport.http": "Streamable HTTP",
  "mcp.signIn": "サインイン",
  "mcp.signingIn": "サインイン中…",
  "mcp.signIn.unconfirmed":
    "再起動後、前回のサインインの結果を確認できませんでした。",
  "mcp.signIn.aria": "{{server}} にサインイン",
  "mcp.signingIn.aria": "{{server}} にサインイン中…",
  "mcp.reconnect": "再接続",
  "mcp.reconnect.aria": "{{server}} に再接続",
  "mcp.status.ready": "接続済み",
  "mcp.status.disabled": "無効",
  "mcp.status.disconnected": "未接続",
  "mcp.status.connecting": "接続中…",
  "mcp.status.failed": "接続に失敗しました",
  "mcp.status.authorizationRequired": "サインインが必要です",
  "mcp.form.name.aria": "サーバー名",
  "mcp.form.transport.aria": "トランスポート",
  "mcp.form.args": "引数",
  "mcp.form.args.add": "引数を追加",
  "mcp.form.args.value": "引数",
  "mcp.form.env": "環境変数",
  "mcp.form.env.add": "変数を追加",
  "mcp.form.env.invalid": "環境変数ごとに異なる名前を入力してください。",
  "mcp.form.env.clear": "保存済みの環境変数を削除",
  "mcp.form.env.targetChanged":
    "プロセスの対象が変わりました。新しい環境変数を入力するか、保存済みの値を削除してください。",
  "mcp.form.url.aria": "サーバー URL",
  "mcp.form.auth.placeholder": "認証トークン（任意）",
  "mcp.form.auth.keep": "空欄のままにすると保存済みのトークンを保持します",
  "mcp.form.auth.clear": "保存済みの認証情報を削除",
  "mcp.form.auth.originChanged":
    "エンドポイントのオリジンが変わりました。新しい認証情報を入力するか、保存済みの値を削除してください。",
  "mcp.form.auth.aria": "認証トークン",
  "mcp.form.headers": "リクエストヘッダー",
  "mcp.form.headers.add": "ヘッダーを追加",
  "mcp.form.headers.invalid": "ヘッダーごとに異なる名前を入力してください。",
  "mcp.form.headers.clear": "保存済みのヘッダーを削除",
  "mcp.form.headers.originChanged":
    "エンドポイントのオリジンが変わりました。新しいヘッダーを入力するか、保存済みの値を削除してください。",
  "mcp.form.rows.name": "名前",
  "mcp.form.rows.value": "値",
  "mcp.form.rows.remove": "行を削除",
  "mcp.form.rows.replace": "保存済みの値を置き換え",
  "mcp.form.description.aria": "説明",
  "mcp.import": "JSON からインポート",
  "mcp.import.confirm": "インポート",
  "mcp.importing": "インポート中…",
  "mcp.import.ok_other": "{{count}} 個のサーバーをインポートしました",
  "mcp.import.partial_other":
    "{{total}} 件中 {{count}} 件をインポートしました。",
  "mcp.import.invalidJson": "有効な JSON を入力してください。",
  "mcp.import.invalidShape":
    "「mcpServers」オブジェクトを含む有効な MCP 設定を使用してください。",
  "mcp.import.invalidName":
    "サーバー名「{{server}}」が Runtime の命名規則に合いません。キーを修正して再試行してください。",
  "mcp.import.missingTransport":
    "サーバー「{{server}}」にコマンドまたは URL のどちらか一方だけを指定してください。",
  "mcp.import.missingCommand":
    "サーバー「{{server}}」にコマンドを追加してください。",
  "mcp.import.missingUrl": "サーバー「{{server}}」に URL を追加してください。",
  "mcp.import.empty":
    "「mcpServers」の下にサーバーを 1 つ以上追加してください。",
  "mcp.tools.enabled": "有効",
  "mcp.tools.autoApprove": "自動承認",
  "mcp.tools.enableToView":
    "サーバーを有効にすると、利用できるツールを確認できます。",
  "mcp.tools.empty": "このサーバーはツールを公開していません",
  "mcp.tools.enable.aria": "{{tool}} を有効化",
  "mcp.tools.autoApprove.aria": "{{tool}} を自動承認",
  "mcp.error.loadTools": "ツールを読み込めませんでした",
  "mcp.error.loadAutoApproveRules": "自動承認ルールを読み込めませんでした",
  "mcp.testOutcome.timedOut":
    "接続テストがタイムアウトしました。サーバーとハンドシェイクのタイムアウト設定を確認してください。",
  "mcp.testOutcome.failed":
    "サーバーに接続できないか、有効なツール一覧が返されませんでした。設定を確認して再試行してください。",
  "mcp.import.config": "JSON 設定",
  "mcpStatus.mcp_authorization_required":
    "このサーバーは使う前にサインインが必要です。",
  "mcpStatus.mcp_authorization_failed":
    "サインインが完了しませんでした。もう一度お試しください。",
  "mcpStatus.mcp_tool_discovery_failed":
    "接続しましたが、このサーバーは使用可能なツール一覧を返しませんでした。サーバーを確認して再試行してください。",
  "mcpStatus.mcp_configuration_failed":
    "このサーバーの設定または保存済みの認証情報を使用できません。設定を確認して再試行してください。",
  "mcpStatus.mcp_dial_failed":
    "このサーバーに接続できません — コマンドか URL を確認して再試行してください。",
  "common.cancel": "キャンセル",
  "common.close": "閉じる",
  "command.uncertain":
    "元のコマンドの結果は未確認です。別のコマンドを実行したりカタログを切り替えたりする前に照合してください。",
  "command.reconcile": "元のコマンドを照合",
  "command.confirmed": "元の結果を確認済み",
  "read.retained": "最後に受け入れた読み取りを保持しています。",
  "mcp.import.unsupportedTransport":
    "サーバー「{{server}}」の「type」は未対応です。「stdio」か「http」を使ってください。",
  "mcp.import.headerConflict":
    "サーバー「{{server}}」で「{{header}}」が重複しています。宣言を一つにしてください。",
  title: "MCP サーバー",
  retry: "再試行",
  refresh: "更新",
  reading: "読み込み中…",
  "mcp.form.program": "許可されたプログラム",
  "mcp.form.program.none":
    "Runtime の設定で有効になっているプログラムがありません。",
  "mcp.form.program.choose": "プログラムを選択",
  "mcp.form.workspace": "ワークスペース",
  "mcp.form.workspace.default": "指定しない",
  "mcp.form.args.replace": "保存された引数を置き換える",
  "mcp.form.args.required":
    "起動設定の変更には非表示の引数の再入力が必要です。",
  "mcp.form.clearFirst":
    "転送方式を切り替える前に保存された認証情報を削除してください。",
  "mcp.form.timeout": "ハンドシェイクのタイムアウト（ミリ秒）",
  "mcp.form.timeout.invalid":
    "1 ～ {{maximum}} ミリ秒の整数を入力してください。",
  "mcp.import.launch":
    "{{server}} に許可されたプログラムを選択し、ディレクトリ指定時はワークスペースも選択してください。",
  "mcp.tools.unavailable": "現在利用できません",
  "mcp.import.invalidTimeout":
    "{{server}} · 1 ～ {{maximum}} ミリ秒の整数を入力してください。",
};
