# personal-aidev-bridge

ローカルの AI コーディング CLI（Cursor CLI など）と、モバイル Web UI・Slack・Web Push 通知をつなぐ軽量ブリッジです。

主要プロセス:

- `bin/agentd` — arctic-tern 組み込み。Cursor Headless アダプタに加え、PATH に `claude` があれば arctic-tern の `claudecode` も登録。既定 listen は `127.0.0.1:8787`
- `bin/web` — React SPA 配信、共有トークン認証、`agentd` への ReverseProxy。既定 listen は `127.0.0.1:8080`

ホスト上で稼働し、登録済みワークスペース（絶対パス）を切り替えて対象プロジェクトを操作します。

## セキュリティ前提

本プロジェクトは **Tailscale（同一 tailnet）によるネットワーク隔離を前提に設計・開発**しました。

- インターネットへの直接公開（ポート開放、Funnel、一般向けクラウド公開など）は **想定外** であり、公開すると **セキュリティ懸念** が大きいです。
- Web の認証は **共有トークン** 程度の簡易ガードであり、**Tailscale の代わりにはならない**。
- `agentd` は **loopback** 既定です。外からは `web` 経由のみ到達する想定です。
- リモート／モバイルからの正規到達は同一 tailnet です（必要に応じて Tailscale Serve の HTTPS。詳細は後述の Web Push 節）。

## 導入前提

### 必須

- **Go** `1.27.0` 以上（`go.mod` の `go` ディレクティブ）
- **Node.js + npm** — フロントエンド（`features/web/web/`）のビルドと単体テスト用。ランタイムの `bin/web` / `bin/agentd` 起動には不要。参考: Node.js 24.x（開発ホスト確認値。`package.json` の `engines` は未 pin）
- **Cursor Headless CLI（`agent`）** — PATH 上で実行可能であること（`agent --version`）
- **Tailscale（必須）** — ホストとクライアント端末が同一 tailnet に参加すること。セキュリティ境界の前提であり、「あると便利」な任意ツールではありません

### 任意

- **Claude Code CLI（`claude`）** — PATH 上にあれば `claudecode` エージェントが使える。Web UI の新規セッションで「Claude Code」を選択可能
- Slack Bot Token（`PAB_SLACK_BOT_TOKEN`）— Slack 通知を使う場合（後述）
- VAPID 鍵 — Web Push を使う場合（後述）

## ビルド

リポジトリ root で:

```bash
./scripts/process/build.sh
```

成功すると `bin/agentd` と `bin/web` が生成されます。

`--skip-frontend` は開発用の高速オプションです。**初回導入・本番相当ではフルビルド**（フラグなし）を使ってください。

## 設定

設定ファイルの役割:

- `settings/agentd.yaml` — agentd / arctic-tern 設定
- `settings/web.yaml` — `listen_addr` / `agentd_url` / `auth_token_env` / workspaces・push・slack パス
- `settings/workspaces.yaml` — 登録ワークスペース一覧（`name` と絶対パス `path`）。ホスト固有のため gitignore。見本は `settings/example/workspaces.yaml`

見本からのコピー（初回）:

```bash
cp settings/example/agentd.yaml settings/agentd.yaml
cp settings/example/web.yaml settings/web.yaml
cp settings/example/workspaces.yaml settings/workspaces.yaml
```

既存の `settings/*.yaml` を上書きしたくない場合は `tmp/agentd.yaml` / `tmp/web.yaml` へコピーし、`restart_root_apps.sh` の優先ルールを使います。`settings/workspaces.yaml` は example をコピーしたあと `path` をこのホストの実ディレクトリ絶対パスに直すか、ログイン後の Web UI から登録してください。

必須環境変数:

- `PAB_WEB_TOKEN`（`settings/web.yaml` の `auth_token_env`）を設定してから `bin/web` を起動する。トークンは git に入れない。

ローカル上書き:

- `scripts/utils/restart_root_apps.sh` は `tmp/agentd.yaml` / `tmp/web.yaml` があればそれを優先し、無ければ `settings/` を使う
- web 起動時は `tmp/vapid.env` / `tmp/web.env` があれば source する

秘密・ランタイムデータ（トークン、VAPID 秘密鍵、`settings/push_subscriptions.yaml`、`settings/slack_threads.yaml`、ホスト固有の `settings/workspaces.yaml` など）はコミットしないでください。

## 起動

推奨（root の agentd / web を止め直す）:

```bash
./scripts/utils/restart_root_apps.sh --dry-run   # 確認
./scripts/utils/restart_root_apps.sh
```

手動起動する場合の順序は **agentd → web** です（既定 listen は agentd `127.0.0.1:8787`、web `127.0.0.1:8080`）。

疎通確認:

1. `curl -sS http://127.0.0.1:8080/healthz`
2. ブラウザで Web UI を開き、共有トークンでログインする（リモートからは同一 tailnet 経由。Push 利用時は Serve HTTPS）

PID / ログの既定場所:

- `tmp/agentd.pid` / `tmp/web.pid`
- `tmp/agentd.log` / `tmp/web.log`

## ワークスペース

次のいずれかで登録します。

- `settings/workspaces.yaml` を事前編集する
- ログイン後の Web UI から登録する

`path` はホスト上の **既存ディレクトリの絶対パス** です（Git リモートからの自動 clone はしません）。

導入完了の目安: ワークスペースを選択し、セッションを開始して短いターンを送信できること。

### Markdown ビューア

登録済みワークスペース配下の `.md` を、Web 上で読み取り専用のレンダリング表示（GFM、Mermaid 図対応）で閲覧できます。

- 開き方: メニューの「Markdown 一覧」、チャット内のアシスタント本文に出る md パス（リンク化）、または `/?work_dir=<abs>&md=<relative>`（ログイン済みの場合）。
- 対象は登録ワークスペース配下の `.md` のみ（`.git` / `node_modules` と、ワークスペース外を指す symlink は対象外、上限 2 MiB）。
- md 内の生 HTML は描画せず、画像は読み込みません（`[画像: alt]` 表示）。リンクは `http(s)` のみ有効です。

## トラブルシュート

1. `PAB_WEB_TOKEN` 未設定／短すぎ → `bin/web` 起動失敗またはログイン不可。env を確認する（`tmp/web.env` を source してもよい）。
2. `agent` が PATH に無い → ターン実行不可。`agent --version` で確認する。
3. agentd 未起動 → web 経由 API が失敗する（503 等）。`tmp/agentd.log` を見つつ `./scripts/utils/restart_root_apps.sh` で止め直す。
4. 平文 HTTP で Push しようとした → secure context 不足。後述の Web Push 節（Tailscale Serve HTTPS）を使う。

## Slack 通知（セッションスレッド）

**オプション機能**（導入の必須手順ではない）。

ターン完了／失敗を **全セッション共通の単一チャネル**へ投稿します。セッションごとに親メッセージ（スレッド）を立て、ターンごとに同じスレッドへコメントします。

1. Slack App に Bot Token（`xoxb-...`）を発行し、少なくとも `chat:write` を付与する。対象チャネルへ Bot を招待する。
2. 環境変数 `PAB_SLACK_BOT_TOKEN` にトークンを載せる（git に入れない）。
3. `settings/web.yaml` でチャネルを指定する:

   - `slack_bot_token_env: PAB_SLACK_BOT_TOKEN`
   - `slack_channel_id: "C0123456789"`（空のままだと Slack 通知は無効）
   - `slack_threads_path: settings/slack_threads.yaml`（セッション→`thread_ts` のマップ。gitignore）
   - `slack_mention_user_ids: ["U012ABCDEF"]`（任意。空ならメンション無し。親とターン返信の先頭に `<@…>`）

4. `bin/web` 起動ログに `slack notify enabled (channel=...)` が出れば有効。トークンまたは `channel_id` が無いときは `slack notify disabled` で起動を継続する（Web Push には影響しない）。

仕様: [003-SlackSessionThreadNotify.md](prompts/phases/000-foundation/branches/feat-skill-close/ideas/003-SlackSessionThreadNotify.md)、[003-SlackNotifyMentions.md](prompts/phases/000-foundation/branches/main/ideas/003-SlackNotifyMentions.md)

## Web Push 通知（デバイス向け）

**オプション機能**（導入の必須手順ではない）。

ターン完了／失敗を端末の通知として受け取るには、**サーバ側で VAPID を有効にし、デバイスからは HTTPS（secure context）で開く**必要があります。平文の `http://100.x.x.x:8080` だけでは Service Worker / Push 購読は動きません。

**正規の Push 用 URL（決着）**: Tailscale Serve の MagicDNS HTTPS（**tailnet 内のみ**。Funnel によるインターネット公開はしない）  
例: `https://<hostname>.tailXXXX.ts.net/`（このホストでは `https://pf-poc-dev.tail46268b.ts.net/`）  
参照: `backlog:e2511d63-5cff-42b1-a6bd-354ced888f2b`

### サーバ側（ホストで一度）

1. **VAPID 鍵を生成**し、環境変数に載せる（秘密鍵は git に入れない。例: gitignore 済みの `tmp/vapid.env`）:

   ```bash
   # リポジトリ root で。成果は tmp/ 配下のためコミットされない。
   cat > tmp/gen_vapid.go <<'EOF'
   package main
   import (
     "fmt"; "os"
     webpush "github.com/SherClockHolmes/webpush-go"
   )
   func main() {
     priv, pub, err := webpush.GenerateVAPIDKeys()
     if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
     fmt.Printf("export PAB_VAPID_PUBLIC_KEY=%q\n", pub)
     fmt.Printf("export PAB_VAPID_PRIVATE_KEY=%q\n", priv)
   }
   EOF
   (cd features/web && go run ../../tmp/gen_vapid.go) > tmp/vapid.env
   chmod 600 tmp/vapid.env
   rm -f tmp/gen_vapid.go
   ```

   `settings/web.yaml` の既定では次を参照します。

   - `vapid_public_key_env: PAB_VAPID_PUBLIC_KEY`
   - `vapid_private_key_env: PAB_VAPID_PRIVATE_KEY`
   - `vapid_subject`: 連絡用メールアドレスのみ（例: `pab-web-push@example.com`）。**`mailto:` は付けない**（webpush-go が付与する。二重になると Apple が `BadJwtToken` で拒否）
   - `push_subscriptions_path: settings/push_subscriptions.yaml`（端末購読の保存先。gitignore）

2. **`bin/web` を鍵付きで起動**する（未設定だとログに `web push disabled` となり UI の通知トグルも出ない）:

   ```bash
   set -a && source tmp/vapid.env && set +a
   ./bin/web -config tmp/web.yaml   # または settings/web.yaml
   ```

   起動ログに `web push enabled` が出ることを確認する。  
   root の agentd/web をまとめて止め直すときは `./scripts/utils/restart_root_apps.sh`（`--dry-run` 可）を使う。

3. **Tailscale Serve で HTTPS を出す**（web は `127.0.0.1:8080` または `0.0.0.0:8080`）:

   ```bash
   # 初回のみ operator 設定が必要な環境あり
   sudo tailscale set --operator="$USER"
   tailscale serve --bg --yes 8080
   tailscale serve status
   ```

   表示された `https://…ts.net/` がデバイスから開く URL です。

4. 疎通確認（ホスト上）:

   ```bash
   curl -sS https://<hostname>.tailXXXX.ts.net/healthz
   # ログイン後:
   curl -sS -b cookies.txt https://<hostname>.tailXXXX.ts.net/api/web/push/vapid-public-key
   # => {"enabled":true,"public_key":"..."}
   ```

### デバイス側: iOS（Safari）

iOS の Web Push は **ホーム画面に追加した PWA** からのみ利用できます（通常の Safari タブだけでは購読できません）。**iOS 16.4 以降**が必要です。

1. iPhone / iPad が同じ Tailscale ネットワークに参加していることを確認する（Tailscale アプリで接続）。
2. **Safari** で Push 用 HTTPS URL（`https://…ts.net/`）を開く。平文 HTTP や Chrome アプリ内ブラウザは使わない。
3. 共有トークンでログインする。
4. Safari の共有ボタン → **ホーム画面に追加** → 追加する。
5. ホーム画面のアイコンからアプリを開く（ステータスバー下に Safari UI が無い standalone 表示であること）。
6. メニュー（ハンバーガー）内の **「通知をオン」** をタップし、システムの通知許可ダイアログで **許可** する。
7. 設定アプリ → 通知 → 追加したアプリ名 で通知がオンか確認する（集中モードで抑止されていないかも見る）。
8. 動作確認: ホストから短いターンを完了させ、ロック画面／バナーに通知が来るか見る。通知タップで該当セッションのディープリンクが開く。

うまくいかないとき:

- ホーム画面から開いていない（Safari タブのまま）→ 追加し直してアイコンから起動。
- `通知をオン` ボタンが無い → サーバの VAPID が無効（`enabled:false`）。ホスト設定を見直す。
- ボタンを押しても購読できない／直後にエラーが出る → 「通知をオン」の下の赤いメッセージを確認。ホストの `settings/push_subscriptions.yaml` に `endpoint` が増えていなければサーバ未保存（再押下前に web を最新ビルドへ）。
- 許可を一度拒否した → 設定アプリの Safari / そのサイトの通知、またはホーム画面アイコンを削除して手順をやり直す。

### デバイス側: Android（Chrome 推奨）

1. 端末が同じ Tailscale ネットワークに参加していることを確認する。
2. **Chrome** で Push 用 HTTPS URL（`https://…ts.net/`）を開く（平文 HTTP では Push API が使えない）。
3. 共有トークンでログインする。
4. （推奨）Chrome メニュー → **ホーム画面に追加** / 「アプリをインストール」で PWA 化する。タブのままでも購読は可能なことが多いが、バックグラウンドで安定しやすい。
5. メニュー内の **「通知をオン」** をタップし、システムダイアログで **許可** する。
6. サイトの通知がブロックされていないか、Chrome のサイト設定 → 通知 で確認する。電池最適化で Chrome / 当該 PWA が強く制限されていないかも見る。
7. 動作確認: ホストでターンを完了させ、通知が届くこと。タップでセッションが開くこと。

うまくいかないとき:

- `このブラウザは Push 通知に対応していません` → WebView や非対応ブラウザ。Chrome を使う。
- トグルが無い → VAPID 無効（サーバ側）。
- 購読直後だけ届く／届かない → Serve の HTTPS URL で開き直しているか、購読が `settings/push_subscriptions.yaml` に増えているかをホストで確認する。

### 関連コード・仕様

- 実装の骨格: [feat-core/ideas/003-PWAAndWebPushNotifications.md](prompts/phases/000-foundation/branches/feat-core/ideas/003-PWAAndWebPushNotifications.md)
- 通知タップのディープリンク: [feat-push-notification/ideas/000-PushNotifyURLAndLaunchParams.md](prompts/phases/000-foundation/branches/feat-push-notification/ideas/000-PushNotifyURLAndLaunchParams.md)
- 本 README の設定手順の仕様化: [feat-push-notification/ideas/005-DeviceWebPushSetup.md](prompts/phases/000-foundation/branches/feat-push-notification/ideas/005-DeviceWebPushSetup.md)

## 関連リンク

- 本 README 導入充実の仕様: [000-README-Onboarding.md](prompts/phases/000-foundation/branches/main/ideas/000-README-Onboarding.md)
- モジュール構成: [000-ModuleAndDirectoryArchitecture.md](prompts/phases/000-foundation/branches/feat-core/ideas/000-ModuleAndDirectoryArchitecture.md)
- ワークスペース登録: [002-WorkspaceRegistry.md](prompts/phases/000-foundation/branches/feat-core/ideas/002-WorkspaceRegistry.md)
- Web Push 手順: [005-DeviceWebPushSetup.md](prompts/phases/000-foundation/branches/feat-push-notification/ideas/005-DeviceWebPushSetup.md)
- Markdown ビューア: [004-WebMarkdownViewer.md](prompts/phases/000-foundation/branches/main/ideas/004-WebMarkdownViewer.md)
- Slack 通知: [003-SlackSessionThreadNotify.md](prompts/phases/000-foundation/branches/feat-skill-close/ideas/003-SlackSessionThreadNotify.md)
