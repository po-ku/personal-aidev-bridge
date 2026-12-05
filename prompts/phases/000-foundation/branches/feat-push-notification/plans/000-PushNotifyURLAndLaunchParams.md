# 000-PushNotifyURLAndLaunchParams

> **Source Specification**: [000-PushNotifyURLAndLaunchParams.md](../ideas/000-PushNotifyURLAndLaunchParams.md)

## Goal Description

ターン完了／エラーの Web Push ペイロードに `work_dir` とディープリンク `url` を載せ、Service Worker の `notificationclick` がその URL を開き、SPA が `/?work_dir=...&session=...` を解釈して対象ワークスペースの対象セッション（チャット）を開けるようにする。あわせて、現行の `POST /messages` が `work_dir` クエリを付けておらず `notify.Event.WorkDir` が空になる経路を修正する。

## User Review Required

None.

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-D1: Push ペイロードに `session_id` / `work_dir` / `url` | Proposed Changes > `features/web/internal/push/deeplink.go`、`notifier.go`、`notifier_test.go` |
| REQ-D1 前提: `Event.WorkDir` が実経路で埋まる | Proposed Changes > `features/web/web/src/api/sessions.ts`（`sendMessageStream`）、`handler_test.go`、統合テストの `drainMessageStream` |
| REQ-D2: 起動 URL 形式 `/?work_dir=...&session=...`、SW は `url` 優先 | Proposed Changes > `deeplink.go`、`sw.js`、`launchParams.ts` |
| REQ-D3: `notificationclick` で navigate/focus または openWindow | Proposed Changes > `features/web/web/public/sw.js`（`dist/sw.js` はビルド反映） |
| REQ-D4: SPA が起動パラメタを解釈してセッションを開く | Proposed Changes > `launchParams.ts`、`App.tsx`、`App.test.tsx` |
| REQ-DO1: 同一セッション表示中の再フェッチ抑制 | 先送り（必須 REQ-D1〜D4 を優先。フォーカスのみ最適化は後続） |
| 制約: `manifest` の `start_url` は `/` のまま | 変更なし（確認のみ） |
| 制約: 認証トークンをペイロードに載せない | `notifier.go` のペイロードキーを title/body/session_id/work_dir/url/kind に限定 |
| 検証シナリオ 1（ペイロード） | `notifier_test.go` + `web_push_test.go`（トリガ回帰） |
| 検証シナリオ 2〜3（起動パラメタ／フォールバック） | `App.test.tsx` |
| 検証シナリオ 4（既存窓の切替） | `sw.js` の navigate 契約 + SPA のマウント時解釈（Playwright 未導入のため SW 実クリック E2E は対象外、理由を Verification Plan に記載） |

## Proposed Changes

依存関係順・テスト先行（TDD）で記述する。

### 1. Deep Link URL（Go・正本）

#### [NEW] `features/web/internal/push/deeplink_test.go`
*   **Description**: `DeepLinkURL` のテーブル駆動テスト。
*   **Technical Design（ケース）**:
    | workDir | sessionID | want |
    | --- | --- | --- |
    | `""` | `"S1"` | `"/"` |
    | `"/ws-a"` | `"S1"` | `"/?session=S1&work_dir=%2Fws-a"`（`url.Values.Encode` のキー順。比較はパースして `work_dir`/`session` を検証してもよい） |
    | `"/ws a"` | `"S 1"` | エンコード済みクエリ（空白が `%20` または `+`） |
    | `"/ws-a"` | `""` | `work_dir` のみ（`session` キー無し） |

#### [NEW] `features/web/internal/push/deeplink.go`
*   **Description**: 通知 URL の正本。
*   **Technical Design**:
    ```go
    package push

    import "net/url"

    // DeepLinkURL returns a same-origin relative URL for notification click / SPA launch.
    // When workDir is empty it returns "/" (do not invent a workspace).
    func DeepLinkURL(workDir, sessionID string) string {
        if workDir == "" {
            return "/"
        }
        q := url.Values{}
        q.Set("work_dir", workDir)
        if sessionID != "" {
            q.Set("session", sessionID)
        }
        return "/?" + q.Encode()
    }
    ```
*   **Logic**:
    1. `workDir == ""` なら即座に `"/"` を返す（仕様: 送信は失敗させずフォールバック）。
    2. それ以外は `url.Values` に `work_dir` をセットし、`sessionID != ""` のときだけ `session` をセットする。
    3. `"/" + "?" + q.Encode()` を返す（クエリ名は `work_dir` と `session`。JSON キー `session_id` とは別名）。

---

### 2. Push ペイロード拡張

#### [MODIFY] `features/web/internal/push/notifier_test.go`
*   **Description**: 既存 `TestWebPushNotifier_SendsAndRemovesGone` を拡張し、送信ペイロード JSON に次が含まれることを検証する。
    *   `session_id` == `"S1"`
    *   `work_dir` == `"/ws-a"`（テスト Event に `WorkDir: "/ws-a"` を追加）
    *   `url` が `DeepLinkURL("/ws-a", "S1")` と一致
    *   `kind` == `"turn_completed"`
*   **追加ケース**: `WorkDir == ""` の Event では `url == "/"` かつ `work_dir` が空文字（またはキー省略ではなく空文字。実装は空文字で統一）。

#### [MODIFY] `features/web/internal/push/notifier.go`
*   **Description**: `Notify` の `json.Marshal` 対象を拡張する。
*   **Technical Design（ペイロード）**:
    ```go
    payload, err := json.Marshal(map[string]string{
        "title":      ev.Title(),
        "body":       ev.Body(),
        "session_id": ev.SessionID,
        "work_dir":   ev.WorkDir,
        "url":        DeepLinkURL(ev.WorkDir, ev.SessionID),
        "kind":       string(ev.Kind),
    })
    ```
*   **Logic**: 認証トークンや VAPID 秘密鍵は含めない。既存の購読走査・410 削除ロジックは変更しない。

---

### 3. `Event.WorkDir` を実経路で埋める（POST /messages の query）

現状 `sendMessageStream` は `_workDir` を受け取るが URL に載せておらず、`sseNotifyReader` の `workDir` が空になる。ディープリンクの前提として修正する。

#### [MODIFY] `features/web/web/src/api/sessions.test.ts`
*   **Description**: `sendMessageStream` が  
    `POST /api/v1/sessions/<id>/messages?work_dir=<urlencoded>`  
    を呼ぶことを検証するケースを追加する（`getSessionHistory` と同様のエンコード）。

#### [MODIFY] `features/web/web/src/api/sessions.ts`
*   **Description**: `sendMessageStream` の `fetch` URL を次に変更する。
    ```ts
    `/api/v1/sessions/${encodeURIComponent(id)}/messages?work_dir=${encodeURIComponent(workDir)}`
    ```
*   **Logic**: 引数名を `_workDir` から `workDir` に戻し、上記クエリを付与する。Body / Accept / SSE 解析は変更しない。

#### [MODIFY] `features/web/internal/server/handler_test.go`
*   **Description**: `TestHandler_NotifiesOnMessageSSEResult` を拡張（または隣接ケースを追加）し、  
    `POST .../messages?work_dir=%2Fws-a` のとき `notify.Event.WorkDir == "/ws-a"` かつ `SessionID == "S1"` になることを検証する。
*   **Technical Design**: `recordingNotifier` が `Event` 全体（または `Kind+SessionID+WorkDir`）をチャネルへ渡すよう変更する。

#### [MODIFY] `tests/integration/web/web_push_test.go`
*   **Description**:
    1. `drainMessageStream` が `work_dir` クエリ付きで `POST /messages` するよう修正する。
    2. `TestWebPushSubscriptionPersistenceAndTrigger` は既存どおりヒット数と 410 削除を確認する（暗号化ペイロードのため中身の JSON 断言は単体テスト側に委ねる）。必要なら作成セッションの `work_dir` を `drainMessageStream` へ渡す。

---

### 4. SPA 起動パラメタ

#### [NEW] `features/web/web/src/launchParams.test.ts` & `features/web/web/src/launchParams.ts`
*   **Description**: URL クエリの解釈ヘルパ。
*   **Technical Design**:
    ```ts
    export type LaunchParams = {
      workDir: string | null;
      sessionId: string | null;
    };

    // parseLaunchParams reads work_dir and session from a query string
    // (location.search または "?..." 形式。leading "?" の有無どちらも可).
    export function parseLaunchParams(search: string): LaunchParams

    // clearLaunchParamsFromHistory replaces the current history entry with "/"
    // (or pathname without search) via history.replaceState.
    export function clearLaunchParamsFromHistory(): void
    ```
*   **Logic**:
    *   `URLSearchParams` で `work_dir` / `session` を取得。空文字は `null` 扱い。
    *   未知のクエリは無視。
    *   `clearLaunchParamsFromHistory` は `window.history.replaceState({}, "", window.location.pathname || "/")` とする（search/hash を落とす）。

#### [MODIFY] `features/web/web/src/App.test.tsx`
*   **Description**: ディープリンク起動の単体テストを追加する（既存モックを再利用）。
*   **テストケース**:
    1. **正常系**: `history.replaceState` で `/?work_dir=%2Fws-a&session=S1` をセットし、`listWorkspaces` が `[{ id:"a", name:"A", path:"/ws-a" }]`、`listSessions("/ws-a")` が `S1` を返し、`getSessionHistory("S1","/ws-a")` が履歴を返す → チャット（`data-testid="chat-messages"` またはセッション表示）が出る。`listSessions` が `/ws-a` で呼ばれ、`getSessionHistory` が呼ばれること。
    2. **`session` のみ**: `/?session=S1` → `listSessions` を自動で呼ばず、手動切替 UI のまま（ワークスペース入力が見える）。
    3. **未知セッション**: `work_dir=/ws-a` かつ一覧に `S1` が無い → ワークスペースは開くが `ChatView` / `chat-messages` は出ない。`getSessionHistory` は呼ばれない。
    4. **未登録 work_dir**: `listWorkspaces` が別パスのみ → 自動 `listSessions` せず、エラー文言または手動 UI に留まる（サイレントに開かない）。
*   **準備**: 各ケース前に `window.history.replaceState({}, "", <url>)`。`getVapidConfig` は既存どおり `enabled: false`。

#### [MODIFY] `features/web/web/src/App.tsx`
*   **Description**: マウント時に起動パラメタを適用する。
*   **Technical Design / Logic**:
    1. 既存の `useEffect`（workspaces / vapid 取得）の流れに合わせ、`listWorkspaces` 解決後（または並行取得後）に `parseLaunchParams(window.location.search)` を読む。
    2. `workDir == null` なら何もしない（手動 UI）。
    3. `workDir != null` のとき:
       *   取得済み `workspaces` に `path === workDir` が無ければ、`wsError`（または専用メッセージ）をセットして終了。`loadWorkspace` しない。
       *   あれば `loadWorkspace(workDir)` 相当を実行し、返ったセッション一覧から `sessionId` に一致するものを探す。
       *   一致があれば `handleSelectSession` 相当（履歴取得＋ `ChatView` 表示）。無ければワークスペース一覧表示のみ。
    4. 適用後（成功・未知セッション・未登録エラーのいずれでも、クエリを消費したなら）`clearLaunchParamsFromHistory()` を呼ぶ（推奨実装として必須扱いにする）。
    5. `popstate` リスナを登録し、同一タブでクエリ付き URL に戻った場合も同様に適用する（クリーンアップで remove）。
*   **Test ID**: 新規必須 UI は既存の `chat-messages` / ワークスペース入力ラベルを利用。追加が必要なら `data-testid="launch-error"` をエラー表示に付与する。

---

### 5. Service Worker

#### [MODIFY] `features/web/web/public/sw.js`
*   **Description**: push ペイロードの `url` / `work_dir` を保持し、`notificationclick` で REQ-D2/D3 どおり開く。
*   **Logic**:
    ```js
    // push:
    //   title, body, session_id, work_dir, url を data に保持
    // notificationclick:
    //   const target =
    //     (data.url && data.url.startsWith("/")) ? data.url
    //     : (data.work_dir
    //         ? "/?" + new URLSearchParams({
    //             work_dir: data.work_dir,
    //             ...(data.session_id ? { session: data.session_id } : {}),
    //           }).toString()
    //         : "/");
    //   既存クライアントがあれば client.navigate(target); return client.focus();
    //   無ければ clients.openWindow(target);
    ```
*   **制約**: `url` が `http` 絶対 URL や `//` で始まる場合は使わずフォールバックする（オープンリダイレクト防止。同一オリジン相対のみ許可）。

#### [MODIFY] `features/web/web/dist/sw.js`
*   **Description**: `public/sw.js` と同一内容にする（またはフロントエンドビルドがコピーするならその経路に従う）。統合テストは配信される `GET /sw.js` を見るため、埋め込み対象と食い違わないこと。

#### 契約の確認（単体または統合の補助）
*   `TestWebPushPWAAssetsAndGracefulDisabled` を拡張し、配信された `sw.js` 本文に `work_dir` および `notificationclick` / `openWindow` が含まれることを確認してよい（回帰の網）。厳密な JS 実行はフロント単体＋ペイロード単体に委ねる。

---

### 6. Integration（回帰）

#### [MODIFY] `tests/integration/web/web_push_test.go`
*   **Description**: 上記 `drainMessageStream` の `work_dir` 付与に加え、必要なら `sw.js` 本文の最低限アサーションを `TestWebPushPWAAssetsAndGracefulDisabled` に追加する。
*   **検証ポイント**: ターン完了でモック Push にヒットすること、410 で購読削除されること（既存）。ペイロード平文の中身は暗号化のため単体テストで担保。

---

## Step-by-Step Implementation Guide

1. [x] **【Red → Green】Go `DeepLinkURL`**: `deeplink_test.go` → `deeplink.go`。
2. [x] **【Red → Green】Notifier ペイロード**: `notifier_test.go` を拡張 → `notifier.go` で `work_dir`/`url` を載せる。
3. [x] **【Red → Green】`sendMessageStream` の `work_dir`**: `sessions.test.ts` → `sessions.ts`。`handler_test.go` で Event.WorkDir 伝播を検証。
4. [x] **【Red → Green】`launchParams`**: `launchParams.test.ts` → `launchParams.ts`。
5. [x] **【Red → Green】`App` ディープリンク**: `App.test.tsx` → `App.tsx`。
6. [x] **【Red → Green】`sw.js`**: `public/sw.js` / `dist/sw.js` を更新。
7. [x] **【Red → Green】統合テスト調整**: `drainMessageStream` に `work_dir` を付与し、`TestWebPush*` を通す。
8. [x] **Verification Plan 実行**: 下記コマンドをすべて実行し、総合判定を実施する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **Integration Tests（Web Push・ディープリンク契約）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebPush"
   ```
   *   **Log Verification**: `bin/web` ログに VAPID 秘密鍵・認証トークン・`panic` が無いこと。

3. **Integration Tests（Web 周辺リグレッション）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWeb"
   ```

4. **E2E Tests（Playwright）について**:
   *   `tests/e2e/` は `.gitkeep` のみで Playwright / Docker 基盤は未導入のため、本計画では **ブラウザ実クリックの E2E は対象外**とする。
   *   代替: (a) Go 単体でペイロードと `DeepLinkURL`、(b) Vitest で SPA 起動パラメタ、(c) `bin/web` 統合で Push トリガと `sw.js` 配信、で検証シナリオ 1〜3 をカバーする。
   *   検証シナリオ 4（実 SW の notificationclick）は基盤導入後の後続課題とする。

### テスト項目設計セルフレビュー（§8.4 相当）

| # | 観点 | 本計画での担保 |
| --- | --- | --- |
| 1 | 正常系 | `DeepLinkURL`・Notifier ペイロード・App ディープリンク・Push トリガ |
| 2 | 異常系・境界 | 空 `work_dir` → `url=/`、`session` のみ、未知 session、未登録 work_dir、SW の非相対 `url` 拒否 |
| 3 | 外部連携 | 統合テストで実 `bin/web` + モック Push Service |
| 4 | データの一貫性 | Event.WorkDir ← query `work_dir` ← `sendMessageStream` |
| 5 | 状態遷移 | クエリ消費後の `replaceState`、410 購読削除（既存） |
| 6 | 設定反映 | VAPID 有効時のみ送信（既存経路） |
| 7 | 副作用 | トークン非含有、秘密鍵非ログ |

*   **網羅性**: REQ-D1〜D4 と検証シナリオ 1〜3 を自動化。シナリオ 4 は基盤不足を明示して代替。
*   **証拠の十分性**: ペイロードは平文を単体で直接断言。SPA は `listSessions`/`getSessionHistory` 呼び出しと `chat-messages` 表示で断言。
*   **迂回排除**: `DeepLinkURL` を Notifier が呼ぶことを `url` 一致で確認。SW は配信本文の契約＋優先順位ロジックをコードレビュー可能な形で固定。
*   **依存関係**: Go URL → Notifier →（WorkDir 供給）sessions API → launchParams → App → sw.js → 統合、のボトムアップ。

### 総合判定プロセス（§9 相当）

上記 1〜3 がすべて exit 0 のあと、次を確認して計画書またはウォークスルーに総合判定結果を書く。

| # | チェック項目 | 確認内容 |
| --- | --- | --- |
| 1 | スキップ | `SKIP` / 条件分岐による実質スキップが無いこと |
| 2 | 部分エラー | ログに `panic` / 秘密鍵漏洩が無いこと |
| 3 | 迂回 | `work_dir` 無しの古い `POST /messages` 経路が残っていないこと（`sessions.ts`） |
| 4 | 設定誤適用 | VAPID 無しでも起動できること（既存 `TestWebPushPWAAssetsAndGracefulDisabled`） |
| 5 | 順序依存 | `TestWebPush*` を単独 `--specify` でも通ること |
| 6 | カバレッジ | 新機能（url/work_dir/SPA）のテストが追加されていること |
| 7 | 外部状態 | モック Push / 一時 work_dir がテスト内で完結していること |

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- `./scripts/process/build.sh`: PASS
- `integration_test.sh --categories web --specify TestWebPush`: PASS（2）
- `integration_test.sh --categories web --specify TestWeb`: PASS（8）

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | なし |
| 2 | 部分的なエラー | ✅ | panic / 秘密鍵漏洩なし |
| 3 | 迂回 | ✅ | `sendMessageStream` に `work_dir` クエリ付与済み |
| 4 | 設定誤適用 | ✅ | VAPID 無効時の既存テスト継続 PASS |
| 5 | 順序依存 | ✅ | `TestWebPush` 単独でも PASS |
| 6 | カバレッジ | ✅ | DeepLinkURL / payload / launchParams / App / sw.js / 統合 |
| 7 | 外部状態 | ✅ | モック Push・一時 work_dir で完結 |

#### 判定理由
必須 REQ-D1〜D4 を単体＋統合で検証済み。Playwright E2E（シナリオ4）は基盤未導入のため計画どおり対象外とし、代替検証でカバーした。

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-push-notification/ideas/000-PushNotifyURLAndLaunchParams.md`
*   **更新内容**: 実装中にエンコード順やエラー表示の細部が確定した場合のみ反映する。

#### （参照のみ・変更任意）`prompts/phases/000-foundation/branches/feat-core/ideas/003-PWAAndWebPushNotifications.md`
*   **更新内容**: REQ-P2 の「対象セッション URL」が本仕様の `/?work_dir&session` で具体化された旨を、必要なら一行追記する（必須ではない）。
