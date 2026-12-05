# 003: PWA 対応と Web Push 通知（通知イベント抽象）

> **前提仕様**: [000-ModuleAndDirectoryArchitecture.md](000-ModuleAndDirectoryArchitecture.md)（完了・検証済み）、[001-WebChatAndStreaming.md](001-WebChatAndStreaming.md)（完了・検証済み）、[002-WorkspaceRegistry.md](002-WorkspaceRegistry.md)（完了・検証済み）

## 1. 背景 (Background)

`000`〜`002` により、モバイル Web UI からワークスペースを選択し、Cursor Headless エージェントと SSE ストリーミングで対話できる基本構成が完成した。

しかし、エージェントのターン実行は数十秒〜数分かかることがあり、モバイル端末のブラウザをバックグラウンドにしたまま完了を待つケースが多い。現状では画面を開き続けないと完了やエラーに気づけず、ホーム画面へのインストール（PWA）にも対応していない。

本仕様では、将来の Slack 連携（REQ-O1）とも共有できる通知イベント抽象（`shared/libs/go/notify`）を導入したうえで、`features/web` に **PWA マニフェスト／Service Worker** および **Web Push（VAPID）購読管理・ターン完了／エラー通知配信** を追加する。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-P1: 通知イベント共通抽象 (`shared/libs/go/notify`)**
  - ルートモジュール配下の `shared/libs/go/notify` に、通知イベント型（`Event`: `Kind` = `turn_completed` / `turn_failed`, `SessionID`, `WorkDir`, `Summary`, `OccurredAt`）および配信インターフェース（`Notifier`）を定義すること。
  - 依存方向ルール（`features/*` → `shared/libs/go/*`）を遵守すること。

- **REQ-P2: PWA マニフェストと Service Worker (`features/web/web/`)**
  - `features/web/web/public/manifest.webmanifest` および Service Worker（`sw.js`）を配置し、`bin/web` の `//go:embed` から同一オリジンで配信できること。
  - `sw.js` は `push` イベントを受信して通知（タイトル・本文）を表示し、`notificationclick` で対象セッション URL を開く（またはフォーカスする）こと。

- **REQ-P3: VAPID 鍵設定と Push 購読管理 API (`features/web`)**
  - `settings/web.yaml` に Push 購読保存先（`push_subscriptions_path`）と VAPID 鍵の環境変数名（`vapid_public_key_env`, `vapid_private_key_env`, `vapid_subject`）を設定できること。VAPID 環境変数が未設定の場合は Push 機能を無効（グレースフルスキップ）として起動できること。
  - 認証保護配下に以下の API を提供すること。
    - `GET /api/web/push/vapid-public-key`: 有効時は `{ "enabled": true, "public_key": "..." }`、無効時は `{ "enabled": false }` を返す。
    - `POST /api/web/push/subscriptions`: ブラウザの `PushSubscription` JSON（`endpoint`, `keys.p256dh`, `keys.auth`）を検証してファイルへ永続化する。
    - `DELETE /api/web/push/subscriptions`: 指定 `endpoint` の購読を解除する。

- **REQ-P4: ターン完了／エラー時の Push 通知トリガ**
  - `features/web` の `/api/v1/sessions/{id}/messages` プロキシ経由でターンが完了（`result`）またはエラー（`error`）になった際、登録済み購読へ `notify.Notifier` 経由で通知を非同期送信すること。
  - 購読先から `404` / `410 Gone` が返った場合は、無効な購読を自動的にストアから削除すること。

- **REQ-P5: Web UI での通知許可・購読トグル**
  - Web UI に「通知を有効にする / 無効にする」操作を提供すること（`vapid-public-key` が `enabled: false` の場合は非表示または無効表示）。

### 2.2 任意要件 (Nice to Have)

- **REQ-PO1: テスト通知送信 API (`POST /api/web/push/test`)**
  - 疎通確認用に即時テスト通知を送るエンドポイントと UI ボタンを提供する。

### 2.3 制約事項・対象外

- **Slack 連携 (`features/slack`)** は本仕様の対象外とし、`shared/libs/go/notify` のインターフェース共有のみに留める。
- **VAPID 秘密鍵のログ出力禁止**: 環境変数から読み込んだ秘密鍵はログやエラー文に一切出力しない。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart LR
    UI["Mobile PWA + sw.js"] -->|"POST /api/web/push/subscriptions"| Web["features/web\n(internal/push)"]
    Web -->|"persist"| SubFile["settings/push_subscriptions.yaml"]
    Web -->|"notify.Event"| Notifier["shared/libs/go/notify"]
    Notifier -->|"Web Push (VAPID)"| PushSvc["Push Service (FCM/APNs)"]
    PushSvc -->|"push event"| UI
```

1. **`shared/libs/go/notify`**: `Event`, `EventKind`, `Notifier` インターフェースを定義。
2. **`features/web/internal/push/`**:
   - `Store`: 原子的書き込みによる購読永続化（`endpoint` をキーに重複排除、`RemoveByEndpoint` で 410 自動削除）。
   - `WebPushNotifier`: `notify.Notifier` 実装（HTTP クライアント差し替え可能にし、単体・統合テストでは `httptest.Server` をモック Push Service として検証する）。
   - `Handler`: `/api/web/push/vapid-public-key`, `/api/web/push/subscriptions`。
3. **`features/web/web/public/`**: `manifest.webmanifest` と `sw.js` を配置し、`index.html` から `<link rel="manifest">` を参照する。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **PWA アセット配信**
   1. `bin/web` を起動し、`GET /manifest.webmanifest` と `GET /sw.js` が `200 OK` で返却される。
2. **VAPID 無効時のグレースフル起動**
   1. VAPID 環境変数を設定せずに `bin/web` を起動しても正常起動し、`GET /api/web/push/vapid-public-key` が `{"enabled":false}` を返す。
3. **購読登録・永続化・解除**
   1. VAPID 鍵を設定して `bin/web` を起動し、`POST /api/web/push/subscriptions` で購読を登録する。
   2. `bin/web` 再起動後も購読が保持されており、`DELETE /api/web/push/subscriptions` で解除できる。
4. **ターン完了時の Push 送信と 410 自動削除**
   1. モック Push Service（`httptest.Server`）を `endpoint` に指定して購読登録する。
   2. ターン完了イベント発火時にモック Push Service へ通知リクエストが届くこと。
   3. モック Push Service が `410 Gone` を返した購読はストアから自動削除されること。

---

## 5. テスト項目 (Testing for the Requirements)

### 5.1 要件と検証テストの対応表

| 要件 ID | 検証内容 | テスト種別 | 対象ファイル / 検証手段 |
| --- | --- | --- | --- |
| REQ-P1 | `notify.Event` 型・依存境界遵守 | Go 単体テスト + 統合テスト | `shared/libs/go/notify/notify_test.go`、`tests/integration/repo/module_layout_test.go` |
| REQ-P2 | `manifest.webmanifest` / `sw.js` の埋め込み配信 | Go 統合テスト | `tests/integration/web/web_push_test.go` |
| REQ-P3 | VAPID 無効時スキップ・購読 CRUD・再起動永続化 | Go 単体テスト + 統合テスト | `features/web/internal/push/store_test.go`、`handler_test.go`、`tests/integration/web/web_push_test.go` |
| REQ-P4 | ターン完了通知送信・410 Gone 自動削除 | Go 単体テスト + 統合テスト | `features/web/internal/push/notifier_test.go`、`tests/integration/web/web_push_test.go` |
| REQ-P5 | UI の通知トグル表示・購読／解除呼び出し | フロントエンド単体テスト | `features/web/web/src/App.test.tsx` |

### 5.2 ビルド・全体検証

1. **全体ビルド＋単体テスト（Go ルート・フロントエンド・各 feature）**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **統合テスト（`web` PWA・Push 購読・通知配信）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebPush"
   ```

3. **統合テスト（全カテゴリのリグレッション確認）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo,agentd,web"
   ```
