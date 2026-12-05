# 000: Push 通知 URL と起動パラメタ（ディープリンク）

> **前提仕様**: [003-PWAAndWebPushNotifications.md](../../feat-core/ideas/003-PWAAndWebPushNotifications.md)（実装済み）  
> **関連**: [002-WorkspaceRegistry.md](../../feat-core/ideas/002-WorkspaceRegistry.md)、ワークスペース単位のセッション隔離

## 1. 背景 (Background)

[003-PWAAndWebPushNotifications.md](../../feat-core/ideas/003-PWAAndWebPushNotifications.md) により、ターン完了／エラー時の Web Push 送信と `notificationclick` による画面復帰の骨格は入った。

しかし現状は次の欠陥があり、通知をタップしても対象セッションのチャットへ戻れない。

1. **通知ペイロードに `work_dir` が無い**  
   `notify.Event` には `WorkDir` が入るが、`WebPushNotifier` の JSON ペイロードは `session_id` / `kind` / `title` / `body` のみ。セッションはワークスペース単位で隔離されているため、`session_id` だけでは復元できない。
2. **通知クリック先 URL（起動パラメタ）が不完全**  
   `sw.js` は `/?session=<id>` を開くだけであり、`work_dir` を含まない。
3. **SPA が起動パラメタを解釈しない**  
   `App.tsx` は URL クエリを読まず、ワークスペース選択・セッション選択を手動操作前提のままになっている。

本仕様は、**通知ペイロード → Service Worker の通知 URL → SPA の起動パラメタ解釈** を一気通貫で直し、通知タップで対象ワークスペースの対象セッションを開けるようにする。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-D1: Push ペイロードにディープリンク情報を含める**
  - ターン完了／エラー通知のペイロードに、少なくとも次を含めること。
    - `session_id`（既存）
    - `work_dir`（絶対パス。`notify.Event.WorkDir` をそのまま載せる）
    - `url`（同一オリジン相対パス。下記 REQ-D2 の起動パラメタ形式）
  - `work_dir` が空の場合は `url` を `/` とし、ワークスペース未指定のフォールバックとする（送信自体は失敗させない）。

- **REQ-D2: 通知クリック時の起動パラメタ形式を固定する**
  - 通知タップで開く（またはフォーカス後に遷移する）URL は次の形式とする。
    - `/?work_dir=<urlencoded-abs-path>&session=<urlencoded-session-id>`
  - クエリ名は API / `notify.Event` と揃える（`work_dir`, `session`）。  
    ※ `session` は URL を短くするためのクエリ名で、ペイロード上の JSON キー `session_id` と対応する。
  - Service Worker はペイロードの `url` を優先して使う。`url` が無い場合のみ `work_dir` + `session_id` から同等の URL を組み立てる。いずれも無ければ `/`。

- **REQ-D3: `notificationclick` で対象 URL を開く／フォーカスする**
  - 既存ウィンドウがあれば、そのクライアントを `navigate(target)` して `focus()` する。
  - 無ければ `clients.openWindow(target)` で開く。
  - `target` は REQ-D2 の相対パス（同一オリジン）とする。

- **REQ-D4: SPA が起動パラメタを解釈してセッションを開く**
  - 初回マウント時（および同一タブ内での `popstate` / 明示的なクエリ付き遷移後）に、URL の `work_dir` と `session` を読むこと。
  - `work_dir` がある場合:
    1. そのパスでワークスペースを読み込む（既存の `loadWorkspace` 相当）。
    2. セッション一覧に `session` があれば選択し、履歴を取得してチャット表示する（既存の `handleSelectSession` 相当）。
  - `work_dir` が登録ワークスペース一覧に無い／一覧取得に失敗した場合は、エラー表示または手動選択 UI に留め、サイレント失敗しないこと。
  - `session` が一覧に無い場合はワークスペース一覧まで開き、チャットは開かない（存在しない ID を無理に選択しない）。
  - 起動パラメタ消費後は `history.replaceState` 等でクエリを除去してよい（任意だが推奨。再読み込みで同じ遷移が再実行されないようにする）。

### 2.2 任意要件 (Nice to Have)

- **REQ-DO1: 既に対象セッションを表示中なら再フェッチを抑制**
  - 通知クリックで同じ `work_dir` + `session` を開く場合、不要な履歴再取得を避けてフォーカスのみ行う。

### 2.3 制約事項・対象外

- PWA `manifest.webmanifest` の `start_url` は `/` のままとする（通常起動はルート。ディープリンクは通知経由のクエリで扱う）。
- 通知ペイロードに認証トークンを載せない。
- Slack 等の他チャネル通知フォーマットは対象外（`notify.Event` 自体のフィールド追加は不要。Web Push JSON のみ拡張）。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
sequenceDiagram
    participant Web as features/web<br/>WebPushNotifier
    participant Push as Push Service
    participant SW as sw.js
    participant SPA as App.tsx

    Web->>Push: payload{title,body,session_id,work_dir,url,kind}
    Push->>SW: push event
    SW->>SW: showNotification(data)
    Note over SW: notificationclick
    SW->>SPA: open/focus /?work_dir=...&session=...
    SPA->>SPA: loadWorkspace(work_dir)<br/>select session + history
```

1. **`features/web/internal/push/notifier.go`**  
   - ペイロード組み立てを共通化し、`work_dir` と `url` を追加する。  
   - `url` 生成は小さな Go 関数（例: `DeepLinkURL(workDir, sessionID string) string`）に切り出し、単体テストでエンコードを固定する。
2. **`features/web/web/public/sw.js`（および build 成果物 `dist/sw.js`）**  
   - `push` で `work_dir` / `url` も `notification.data` に保持する。  
   - `notificationclick` は `data.url` 優先、なければ組み立て、既存の focus / openWindow フローを維持する。
3. **`features/web/web/src/App.tsx`（必要なら小さな `launchParams.ts`）**  
   - `URLSearchParams` から `work_dir` / `session` を読む。  
   - 既存の `loadWorkspace` / `handleSelectSession` を再利用してディープリンク起動を実装する。
4. **契約の単一化**  
   - 「正しい通知 URL」の正本はサーバ側 `DeepLinkURL` とし、SW のフォールバック組み立てはその互換実装とする。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **ペイロードにディープリンクが載る**
   1. VAPID 設定済みで `bin/web` を起動し、モック Push Service を endpoint にした購読を登録する。
   2. ワークスペース `/ws-a` のセッション `S1` でターンを完了させる。
   3. モック Push Service が受けた JSON に `session_id=S1`、`work_dir=/ws-a`、`url=/?work_dir=%2Fws-a&session=S1`（同等の URL エンコード）が含まれる。

2. **通知クリック相当の起動パラメタでチャットが開く**
   1. ログイン済み SPA を `/?work_dir=<登録済み絶対パス>&session=<既存セッションID>` で開く（または同等の初期 URL を与える）。
   2. 当該ワークスペースが選択され、当該セッションのチャット（履歴）が表示される。

3. **不完全パラメタのフォールバック**
   1. `/?session=S1` のみ（`work_dir` 無し）では、従来どおり手動でワークスペースを選ぶ UI に留まり、誤ったワークスペースを推測しない。
   2. `work_dir` はあるが `session` が一覧に無い場合は、ワークスペース一覧まで開きチャットは開かない。

4. **既存ウィンドウがある場合**
   1. すでに SPA を開いた状態で、別セッション向けの通知 URL へ `navigate` 相当の遷移が起きると、新しい `work_dir` / `session` に切り替わる（実装後の SW 経由または同等のクライアント遷移で確認）。

---

## 5. テスト項目 (Testing for the Requirements)

### 5.1 要件と検証テストの対応表

| 要件 ID | 検証内容 | テスト種別 | 対象ファイル / 検証手段 |
| --- | --- | --- | --- |
| REQ-D1 | ペイロードに `work_dir` / `url` が含まれる・エンコードが正しい | Go 単体テスト | `features/web/internal/push/notifier_test.go`（`DeepLinkURL` 含む） |
| REQ-D2 / D3 | `sw.js` が `url` を優先し、欠落時は `work_dir`+`session_id` から組み立てる | フロント単体 or 文字列契約テスト | `sw.js` の挙動を担保するテスト（例: URL 組み立てヘルパの単体、または `sw.js` 内容＋契約テスト） |
| REQ-D4 | 起動パラメタでワークスペース読込＋セッション選択＋履歴表示 | フロント単体テスト | `features/web/web/src/App.test.tsx`（クエリ付き初期表示） |
| REQ-D1 + 回帰 | 実バイナリ経由で Push ペイロードにディープリンクが載る | Go 統合テスト | `tests/integration/web/web_push_test.go`（既存 Trigger 系を拡張） |

### 5.2 ビルド・全体検証

1. **全体ビルド＋単体テスト**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **統合テスト（Web Push・ディープリンク契約）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebPush"
   ```

3. **統合テスト（Web 周辺のリグレッション）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWeb"
   ```
