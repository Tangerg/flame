export const ja: Record<string, string> = {
  title: "モデルプロバイダー",
  "providers.search": "プロバイダーやモデルの役割を検索",
  "providers.search.none": "一致するプロバイダーやモデルの役割はありません",
  "providers.none": "有効なプラグインにモデルプロバイダーがありません",
  "providers.unread": "プロバイダーを読み込めませんでした",
  "providers.ready":
    "プロバイダーの準備ができました。設定を閉じると戻れます。下書きはそのままです。",
  "providers.said.saved": "保存しました。",
  "providers.said.disconnected": "接続を削除しました。",
  "providers.refused.changed":
    "その間に変更されました。最新の内容を確認して、もう一度お試しください。",
  "providers.group.configured": "設定済み",
  "providers.group.available": "追加できるもの",
  "providers.group.plan": "サブスクリプション",
  "providers.group.unavailable": "利用不可",
  "providers.group.unavailable.note":
    "有効なプラグインでは提供されなくなりました。",
  "providers.incomplete": "設定が未完了",
  "providers.connection.launch": "Flame の設定から",
  "providers.connection.managed": "管理対象のキー",
  "providers.enable.named": "{{provider}} を使用",
  "providers.actions": "{{provider}} のその他の操作",
  "providers.connect": "接続",
  "providers.connect.named": "{{provider}} に接続",
  "providers.signIn": "ログイン",
  "providers.signIn.named": "{{provider}} にログイン",
  "providers.account": "アカウントを管理",
  "providers.edit.title": "{{provider}} の接続を編集",
  "providers.disconnect": "接続を削除",
  "providers.disconnect.named": "{{provider}} の接続を削除",
  "providers.disconnect.title": "{{provider}} の接続を削除しますか？",
  "providers.disconnect.saved":
    "API キーを含む保存済みの接続情報が削除されます。再接続するにはキーの入力が必要です。",
  "providers.disconnect.managed":
    "ここでは管理対象のキーを使用しなくなります。キー自体は残ります。",
  "providers.disconnect.address": "保存済みのベース URL が削除されます。",
  "providers.group.plan.note":
    "自分が参加する会話でのみ使えます。スケジュール、自動で進む目標、補助モデルには使えません。",
  "providers.plan": "自分が参加する会話でのみ使えます。",
  "providers.test.unsupported":
    "読み取り専用の接続テストは利用できません。リクエストは送信されていません。",
  "providers.test.notEntitled":
    "サブスクリプションの利用権限がありません。プランとワークスペースを確認してください。",
  "providers.test.quotaExhausted":
    "利用上限に達しました。リセット時刻と超過料金の設定を確認してください。",
  "providers.goBalance":
    "上限を超えた場合の追加料金を避けるには、OpenCode コンソールで「Use balance」をオフにしてください。Go Teams では既定でオンです。",
  "providers.minimaxCredits":
    "M Plan のサブスクリプションキー（sk-cp-）を使用してください。利用枠を使い切ると、MiniMax が購入済みクレジットを消費する場合があります。",
  "providers.mimoKeys":
    "MiMo コンソールに表示されるクラスターを選択してください。テストできるのは個人キー（tp-）のみです。チームキー（ttp-）はテストせずに保存して使用できます。",
  "providers.nano":
    "Subscription only キーを使用してください。残高払いが有効な場合はリクエストをブロックします。",
  "providers.poe":
    "Poe はプラン内と追加購入のポイントを使います。テストでは合計残高を確認します。",
  "providers.ollama":
    "有料クレジットが使われる場合があります。Ollama の支払い設定をご確認ください。",
  "providers.test": "接続をテスト",
  "providers.test.again": "もう一度テスト",
  "providers.test.running": "テスト中…",
  "providers.test.previous": "変更前の接続テスト",
  "providers.test.reachable": "接続は正常です",
  "providers.test.invalidCredentials":
    "プロバイダーが API キーを受け付けませんでした。",
  "providers.test.signedOut": "ログインの有効期限が切れました。",
  "providers.test.notConfigured":
    "プロバイダーの設定が完了していないか、オフになっています。",
  "providers.test.timedOut": "プロバイダーから時間内に応答がありませんでした。",
  "providers.test.failed":
    "プロバイダーに接続できないか、テストリクエストが拒否されました。",
  "providers.test.unknown": "テストの結果は不明です。",
  "providers.models.unread": "モデルを読み込めませんでした",
  "providers.form.apiKey": "API キー",
  "providers.form.apiKey.saved":
    "キーは保存済みです。空欄のままにすると引き続き使用します。",
  "providers.form.apiKey.managed":
    "管理対象のキーを使用中です。空欄のままにすると引き続き使用します。",
  "providers.form.apiKey.launch":
    "Flame の設定にあるキーを使用中です。ここに入力すると、そのキーに切り替わります。",
  "providers.form.apiKey.missing": "API キーを入力してください。",
  "providers.form.apiKey.retargeted":
    "ベース URL が変わりました。API キーを入力し直してください。",
  "providers.form.apiKey.refused":
    "このキーは使用できません。キーとベース URL を確認してください。",
  "providers.form.baseUrl": "ベース URL",
  "providers.form.baseUrl.optional":
    "ゲートウェイやプロキシを使う場合にのみ入力します。",
  "providers.form.baseUrl.version":
    "/v1 などのバージョンパスを含む、完全な API アドレスを入力してください。",
  "providers.form.baseUrl.mount":
    "{{suffix}} は不要です。リクエスト時に自動で追加されます。",
  "providers.form.baseUrl.sends": "リクエストの送信先は {{address}} です。",
  "providers.form.baseUrl.suffix":
    "アドレスは {{suffix}} で終わる必要があります。",
  "providers.form.baseUrl.missing": "ベース URL を入力してください。",
  "providers.form.baseUrl.invalid":
    "http:// または https:// で始まるアドレスを入力してください。ユーザー名、クエリ、フラグメントは使えません。",
  "providers.roles": "モデルの役割",
  "providers.role.unread": "読み込めませんでした",
  "providers.role.off":
    "このモデルは使用できません。プロバイダーが未接続か、オフになっています。",
  "providers.role.unlisted": "プロバイダーのモデル一覧にありません。",
  "providers.utility": "補助モデル",
  "providers.utility.use": "要約、タイトル、事実の抽出に使います。",
  "providers.utility.unset": "Runtime の既定モデル",
  "providers.embedding": "埋め込みモデル",
  "providers.embedding.use":
    "プロジェクト資料の追加や検索、関連するメモリの検索に使います。",
  "providers.embedding.unset": "オフ",
  "providers.embedding.custom": "カスタム…",
  "providers.embedding.customTitle": "カスタム埋め込みモデル",
  "providers.embedding.provider": "プロバイダー",
  "providers.embedding.choose": "プロバイダーを選択",
  "providers.embedding.name": "モデル ID またはデプロイ名",
  "providers.embedding.invalid":
    "空白や不可視文字を含まない {{limit}} 文字以内の名前を入力してください。",
  "providers.embedding.byName": "モデル名の指定が必要です",
  "providers.embedding.unavailable":
    "このプロバイダーでは埋め込みモデルを利用できなくなりました。",
  "providers.embedding.none":
    "埋め込みモデルを提供するプロバイダーに接続するか、既存の接続を有効にしてください。",
};
