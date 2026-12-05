# 005: デバイス向け Web Push の有効化と手順書

> **前提仕様**: [feat-core/ideas/003-PWAAndWebPushNotifications.md](../../feat-core/ideas/003-PWAAndWebPushNotifications.md)（PWA / VAPID / 購読 API / ターン完了 Push）  
> **関連**: [000-PushNotifyURLAndLaunchParams.md](000-PushNotifyURLAndLaunchParams.md)（通知タップのディープリンク）  
> **手順書（正本の一部）**: リポジトリ直下 [README.md](../../../../../../README.md) の「Web Push 通知（デバイス向け）」

## 1. 背景 (Background)

コード上の Web Push（VAPID ゲート、購読 CRUD、SSE 完了時送信、`sw.js`）は feat-core `003` と本ブランチ `000` で入っている。しかし実機で通知を受けるには、次が揃っていないと UI の「通知をオン」すら出ない／購読が失敗する。

1. **ホストで VAPID 環境変数が未設定**だと `web push disabled` となり `GET /api/web/push/vapid-public-key` は `enabled:false`。
2. **平文 HTTP（Tailscale IP 直打ち）**は secure context ではないため、モバイルの Service Worker / PushManager が使えない。
3. **デバイス手順**（特に iOS はホーム画面追加必須）が README に無く、再現・引き継ぎが難しい。

本仕様は、サーバ設定の必須項目を固定し、iOS / Android それぞれの端末操作を README に分離して書くことを要件化する。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-PS1: VAPID による Push 有効化手順を文書化する**
  - `PAB_VAPID_PUBLIC_KEY` / `PAB_VAPID_PRIVATE_KEY`（`settings/web.yaml` の env 名）を設定したうえで `bin/web` を起動すると Push が有効になること、を README に書くこと。
  - 秘密鍵をリポジトリにコミットしないこと（例: `tmp/vapid.env` は既存どおり gitignore）。
  - 購読保存先 `settings/push_subscriptions.yaml` はランタイムデータとして gitignore すること。

- **REQ-PS2: Push 用 URL は HTTPS（secure context）とする**
  - デバイスからの Push 購読・通知受信に使う URL は HTTPS であること。
  - **決着**: Tailscale Serve の MagicDNS HTTPS を正規 URL とする（tailnet 内のみ。Funnel は使わない。web は loopback または全 IF の `:8080`、Serve が TLS 終端）。  
    — `backlog:e2511d63-5cff-42b1-a6bd-354ced888f2b`
  - 平文 `http://100.x:8080` は Push 対象外と README に明記すること。

- **REQ-PS3: README にデバイス手順を OS 別に書く**
  - リポジトリ直下 `README.md` に、少なくとも次を **iOS 節**と **Android 節**に分けて記載すること。
  - **iOS（Safari）**:
    1. 同一 Tailnet 接続
    2. Safari で HTTPS URL を開く
    3. ログイン
    4. ホーム画面に追加
    5. ホーム画面アイコンから起動（standalone）
    6. 「通知をオン」＋システム許可（iOS 16.4+）
    7. 失敗時の典型原因（タブのまま／VAPID 無効／拒否済み）
  - **Android（Chrome 推奨）**:
    1. 同一 Tailnet 接続
    2. Chrome で HTTPS URL を開く
    3. ログイン
    4. （推奨）ホーム画面追加
    5. 「通知をオン」＋システム許可
    6. サイト通知ブロック／電池最適化への注意
    7. 失敗時の典型原因

- **REQ-PS4: ホスト疎通の確認コマンドを README に含める**
  - `healthz` が 200 であること、ログイン後 `vapid-public-key` が `enabled:true` であること、を確認する例を書くこと。

### 2.2 任意要件 (Nice to Have)

- **REQ-PSO1: VAPID 生成用の `scripts/` ラッパ**
  - README のワンショット `go run` を `scripts/utils/generate_vapid_env.sh` 等に切り出してもよい。
- **REQ-PSO2: PWA アイコン**
  - `manifest.webmanifest` への icons 追加（ホーム画面見た目）。Push 自体の必須条件ではない。

### 2.3 制約・対象外

- Push 送信ロジック・購読 API・`sw.js` の契約変更は対象外（既存 003 / 000 のまま）。
- Tailscale Funnel（インターネット公開）は対象外。
- 実機へのエージェントによる操作自動化（クラウドデバイスファーミング等）は対象外。検証はホスト側 API 確認＋README 手順の人手。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart LR
  Dev["iOS PWA / Android Chrome"] -->|"HTTPS MagicDNS"| Serve["Tailscale Serve TLS"]
  Serve --> Web["bin/web :8080"]
  Web -->|"VAPID env set"| Push["Web Push"]
  Push --> FCM_APNs["Push Service"]
  FCM_APNs --> Dev
```

1. **ランタイム**: ホストで VAPID を `tmp/vapid.env` 等に置き `bin/web` を再起動。`tailscale serve --bg 8080` で HTTPS を出す。
2. **文書**: `README.md` にサーバ手順＋ iOS / Android 節を書く（本仕様 REQ-PS3 の箇条を欠かさない）。
3. **gitignore**: `settings/push_subscriptions.yaml` を追加。
4. **コード変更は最小**: 本仕様の Must は設定・文書・ignore。アプリ本体の挙動変更は不要（既にトグルと API がある）。

---

## 4. 検証シナリオ (Verification Scenarios)

1. VAPID 未設定で起動すると `vapid-public-key` が `enabled:false` で、UI に通知トグルが出ない（既存挙動の回帰確認）。
2. VAPID 設定＋ Serve HTTPS のあと、ログイン済みで `vapid-public-key` が `enabled:true` になる。
3. README の iOS 節どおりにホーム画面追加した端末で「通知をオン」ができ、ターン完了で通知が届く（人手）。
4. README の Android 節どおりに Chrome（推奨 PWA）で購読でき、ターン完了で通知が届く（人手）。
5. 平文 HTTP URL では購読できない／非対応エラーになることが README 上で分かる。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-PS1 / PS2（ホスト） | 手動またはシェル: VAPID 付き起動ログ `web push enabled`、HTTPS で `vapid-public-key` が `enabled:true`。秘密鍵が git 追跡されないこと（`git check-ignore tmp/vapid.env`） |
| REQ-PS1（購読ファイル） | `git check-ignore settings/push_subscriptions.yaml` が ignore と判定 |
| REQ-PS3 / PS4 | README に iOS / Android 見出しと疎通コマンドが存在すること（文書レビュー。必要ならリポジトリ試験で見出し文字列を固定してもよい） |
| 既存 Push 回帰 | 下記ビルド・統合 |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. Web Push 統合テスト:
   `scripts/process/integration_test.sh --categories "web" --specify "WebPush"`

3. （実機通知の E2E は Playwright 未導入のため必須としない。シナリオ 3〜4 は人手）

---

## 6. 決定事項（決着）

- Push 用正規 URL = Tailscale Serve の MagicDNS HTTPS（tailnet 内のみ。Funnel なし） — `backlog:e2511d63-5cff-42b1-a6bd-354ced888f2b`（決着）
