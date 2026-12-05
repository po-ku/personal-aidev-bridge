# 003-PWAAndWebPushNotifications

> **Source Specification**: [003-PWAAndWebPushNotifications.md](../ideas/003-PWAAndWebPushNotifications.md)

## Goal Description

ルートモジュールに通知イベント共通抽象（`shared/libs/go/notify`）を追加し、`features/web` に PWA マニフェスト／Service Worker 配信、VAPID 鍵設定＋Web Push 購読管理 API、SSE プロキシ経由のターン完了／エラー通知配信（410 Gone 自動削除）、および Web UI の通知トグルを実装する。

## User Review Required

1. **Web Push 送信ライブラリの選定（承認済み）**: 外部依存を最小限に抑えるため、本計画では `github.com/SherClockHolmes/webpush-go` を `features/web/go.mod` に追加して RFC 8291（ECE 暗号化）＋VAPID JWT 署名を行う方針とする（単体・統合テストでは `webpush.Options.HTTPClient` 経由で `httptest.Server` モック Push Service へ送信する）。標準ライブラリのみで自前実装する場合は暗号化・鍵導出の保守負荷が高いため採用しない。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-P1: 通知イベント共通抽象 (`shared/libs/go/notify`) | Proposed Changes > `shared/libs/go/notify/notify.go`、`notify_test.go` |
| REQ-P2: PWA マニフェストと Service Worker の同一オリジン配信 | Proposed Changes > `features/web/web/public/manifest.webmanifest`、`sw.js`、`index.html`、`tests/integration/web/web_push_test.go` |
| REQ-P3: VAPID 鍵設定・未設定時グレースフルスキップ・購読管理 API | Proposed Changes > `features/web/internal/config/config.go`、`features/web/internal/push/store.go`、`handler.go`、`settings/web.yaml` |
| REQ-P4: ターン完了／エラー時の Push 通知トリガ・410 Gone 自動削除 | Proposed Changes > `features/web/internal/push/notifier.go`、`features/web/internal/server/handler.go`、`tests/integration/web/web_push_test.go` |
| REQ-P5: Web UI での通知許可・購読トグル | Proposed Changes > `features/web/web/src/api/push.ts`、`App.tsx`、`App.test.tsx` |
| REQ-PO1: テスト通知送信 API (`POST /api/web/push/test`) | 先送り（必須要件 REQ-P1〜P5 の安定化を優先） |
| 制約: VAPID 秘密鍵のログ出力禁止 | Proposed Changes > `features/web/internal/push/notifier.go`（秘密鍵を構造体内に非公開保持しログ出力しない） |

## Proposed Changes

依存関係順・テスト先行（TDD）で記述する。

### 1. Shared Notification Abstraction (`shared/libs/go/notify/`)

#### [NEW] `shared/libs/go/notify/notify_test.go`
*   **Description**: `Event.Title()` / `Event.Body()` のフォーマットと `NopNotifier` の契約テスト。

#### [NEW] `shared/libs/go/notify/notify.go`
*   **Description**: 全 feature（`web`・将来 `slack`）で共有する通知イベント型と `Notifier` インターフェース。
*   **Technical Design**:
    ```go
    package notify

    import (
        "context"
        "time"
    )

    type EventKind string

    const (
        EventTurnCompleted EventKind = "turn_completed"
        EventTurnFailed    EventKind = "turn_failed"
    )

    type Event struct {
        Kind       EventKind `json:"kind"`
        SessionID  string    `json:"session_id"`
        WorkDir    string    `json:"work_dir,omitempty"`
        Summary    string    `json:"summary,omitempty"`
        OccurredAt time.Time `json:"occurred_at"`
    }

    func (e Event) Title() string
    func (e Event) Body() string

    type Notifier interface {
        Notify(ctx context.Context, ev Event) error
    }

    type NopNotifier struct{}
    func (NopNotifier) Notify(context.Context, Event) error { return nil }
    ```

---

### 2. Backend Config & Push Package (`features/web/internal/config/`, `internal/push/`)

#### [MODIFY] `features/web/internal/config/config_test.go` & `config.go` & `settings/web.yaml`
*   **Description**: `Config` に以下を追加し、未指定時の既定値を補完する。
    ```go
    PushSubscriptionsPath string `yaml:"push_subscriptions_path"` // default: "settings/push_subscriptions.yaml"
    VAPIDPublicKeyEnv     string `yaml:"vapid_public_key_env"`    // default: "PAB_VAPID_PUBLIC_KEY"
    VAPIDPrivateKeyEnv    string `yaml:"vapid_private_key_env"`   // default: "PAB_VAPID_PRIVATE_KEY"
    VAPIDSubject          string `yaml:"vapid_subject"`           // default: "mailto:admin@localhost"
    ```

#### [NEW] `features/web/internal/push/store_test.go` & `store.go`
*   **Description**: 購読情報（`Endpoint`, `Keys.P256dh`, `Keys.Auth`）を原子的書き込みで YAML 永続化する `Store`。`Endpoint` で重複排除し、`RemoveByEndpoint` で削除する。

#### [NEW] `features/web/internal/push/notifier_test.go` & `notifier.go`
*   **Description**: `notify.Notifier` 実装（`WebPushNotifier`）。
*   **Technical Design**:
    *   `SendFunc` を差し替え可能（既定は `webpush.SendNotification`）にし、単体テスト・統合テストで `httptest.Server` に対して送信・`404`/`410 Gone` 時の `Store.RemoveByEndpoint` 自動削除を検証する。
    *   VAPID 秘密鍵はログ・エラーメッセージに一切出力しない。

#### [NEW] `features/web/internal/push/handler_test.go` & `handler.go`
*   **Description**: 認証保護配下で以下を提供する。
    *   `GET /api/web/push/vapid-public-key`: `{ "enabled": bool, "public_key"?: string }`
    *   `POST /api/web/push/subscriptions`: 購読検証・保存（201 Created、不正入力は 400）
    *   `DELETE /api/web/push/subscriptions`: `{ "endpoint": "..." }` で解除（204 No Content）

#### [MODIFY] `features/web/internal/server/handler.go` & `handler_test.go`
*   **Description**: `/api/v1/sessions/{id}/messages`（`POST`）のプロキシ応答ストリームをラップし、SSE の `data:` 行に `"type":"result"` または `"type":"error"` が現れたとき、`notify.Notifier` へ非同期通知を送る（SSE の即時フラッシュを妨げない）。

#### [MODIFY] `features/web/main.go`
*   **Description**: 環境変数から VAPID 鍵を読み込み、両方揃っていれば `push.NewWebPushNotifier`、未設定なら `notify.NopNotifier{}` を生成して `server.NewHandler` と `/api/web/push/` ルートへ配線する。

---

### 3. Frontend PWA & Push Toggle (`features/web/web/`)

#### [NEW] `features/web/web/public/manifest.webmanifest` & `sw.js`
*   **Description**: PWA マニフェストと Service Worker（`push` イベントで `self.registration.showNotification`、`notificationclick` でクライアントをフォーカス／オープン）。`index.html` に `<link rel="manifest" href="/manifest.webmanifest" />` を追加。

#### [NEW] `features/web/web/src/api/push.test.ts` & `push.ts`
*   **Description**: `getVapidConfig()`、`subscribePush(sub)`、`unsubscribePush(endpoint)` API クライアントと単体テスト。

#### [MODIFY] `features/web/web/src/App.tsx` & `App.test.tsx`
*   **Description**: 起動時に `getVapidConfig()` を確認し、`enabled === true` の場合のみ通知トグルボタン（`data-testid="push-toggle-btn"`）を表示する。

---

### 4. Integration Tests (`tests/integration/web/`)

#### [NEW] `tests/integration/web/web_push_test.go`
*   **Description**:
    1. `TestWebPushPWAAssetsAndGracefulDisabled`: `GET /manifest.webmanifest`・`GET /sw.js` が 200、VAPID 未設定起動で `GET /api/web/push/vapid-public-key` が `enabled: false`。
    2. `TestWebPushSubscriptionPersistenceAndTrigger`: VAPID 設定起動 → 購読登録 → 再起動後も保持 → ターン完了時にモック Push Service へ通知送信 → `410 Gone` で自動削除。

---

## Step-by-Step Implementation Guide

1. [x] **Step 1【Red → Green】`shared/libs/go/notify/`**: `notify_test.go` → `notify.go` を実装。
2. [x] **Step 2【Red → Green】`features/web/internal/config/` & `internal/push/`**: Config 拡張、`store`、`notifier`、`handler` を TDD で実装し、`server/handler.go` の SSE 完了検知と `main.go` へ配線。
3. [x] **Step 3【Red → Green】Frontend PWA & Push UI**: `manifest.webmanifest`, `sw.js`, `index.html`, `api/push.ts`, `App.tsx` と単体テストを実装。
4. [x] **Step 4【Red → Green】統合テスト**: `tests/integration/web/web_push_test.go` を作成し、Verification Plan を実行。
5. [/] **Step 5（コミット・遠方知識記録・プッシュ）**: 論理単位でコミットし、Verification Plan の全コマンドと総合判定を実施。

---

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
2. **Integration Tests（`web` Push・PWA）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebPush"
   ```
   *   **Log Verification**: `bin/web` ログに VAPID 秘密鍵・認証トークン・`panic` が出力されていないこと。
3. **Regression Tests（全カテゴリ）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo,agentd,web"
   ```
4. **E2E Tests について**:
   *   Playwright / Docker 基盤は未導入のため対象外とし、`tests/integration/web/web_push_test.go` による実バイナリ `bin/web` + `bin/agentd` + モック Push Service 貫通テストで代替する。

### テスト項目設計セルフレビュー & 総合判定

*   **網羅性**: REQ-P1〜P5 および検証シナリオ 1〜4 を単体・統合テストで網羅。
*   **証拠の十分性**: 410 Gone 自動削除・再起動永続化・PWA アセット配信を実バイナリ統合テストで直接検証。
*   **総合判定**: 上記 1〜3 がすべて exit 0 で通過し、Log Verification に異常が無いことをもって完了とする。

---

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-core/ideas/003-PWAAndWebPushNotifications.md`
*   **更新内容**: 実装中に微修正が生じた場合のみ反映する。
