# 002-ReloadTurnFollow

> **Source Specification**: [002-ReloadTurnFollow.md](../ideas/002-ReloadTurnFollow.md)

## Goal Description

セッションを開き直した直後（一覧選択・ディープリンク）に、実行中ターンがあれば既存の `GET /api/v1/sessions/{id}/events`（`followMessageStream`）で追従し、無ければ（409）履歴表示のまま静かに待機する。送信中の不意切断 follow（001 REQ-S2）と経路を共有し、二重ストリームを防ぐ。

## User Review Required

None.（仕様の仮決定「開封後に follow し 409 なら追従しない」は `backlog:a4994e0e-94e1-4665-84f0-2375152d248b`。実装計画レビューで覆す場合のみ変更。）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-R1: 開封時 follow（一覧・ディープリンク） | Proposed Changes > `App.tsx`（`followActiveTurnAfterHistory`）、`App.test.tsx` |
| REQ-R2: 409 時は静粛フォールバック | Proposed Changes > `App.tsx`（開封 follow の 409 分岐。送信中 409 とは文言を分ける） |
| REQ-R3: 二重ストリーム禁止・切替 abort | Proposed Changes > `App.tsx`（`abortRef` 共通化） |
| REQ-R4: 同一 `applyEvent`・result で概算 context | Proposed Changes > `App.tsx`（開封 follow でも `computeContextUsage`） |
| REQ-RO1 / REQ-RO2 | 先送り（本計画では実装しない） |
| 検証シナリオ 1〜4 | Verification Plan + `App.test.tsx` + 統合（偽 agentd） |
| 仮決定: 409 で実行中判定 | Logic に明記。`backlog:a4994e0e-94e1-4665-84f0-2375152d248b` |

## Proposed Changes

依存関係順・テスト先行（TDD）。フロント単体を主証拠とする（Playwright E2E 基盤は仕様どおり未導入）。

### 1. 開封時 follow（フロント）

#### [MODIFY] `features/web/web/src/App.test.tsx`
*   **Description**: 開封時 follow の失敗ファーストケースを追加する（実装前にレッド）。
*   **ケース（必須）**:
    1. **一覧選択後に follow**: `getSessionHistory` 解決後に `followMessageStream(sess.id, workDir, null, handlers, signal)` が呼ばれる。follow が `text` → `result`（`usage` 付き）を返すと、停止ボタンが一瞬でも出たあと待機に戻り、本文と（usage が窓内なら）`chat-context-usage` が付く。
    2. **ディープリンク後に follow**: `/?work_dir=%2Fws-a&session=S1` で自動選択したあとも `followMessageStream` が呼ばれる（既存 launch テストを拡張）。
    3. **409 静粛**: follow が `ApiError(409, ...)` のとき、大きなエラー文言（送信中再接続用の「ストリームを再接続できませんでした…」）を出さず、`chat-cancel` が残らず、履歴テキストは残る。
    4. **切替で abort**: follow 中に別セッション／WS 切替で `AbortSignal.aborted` になる（既存 abort パターンに合わせる）。
    5. **送信中 follow との非競合**: 送信フロー中は開封 follow を新たに開始しない（選択し直すときは先に abort）。既存「disconnect→follow」ケースが回帰しないこと。
*   **Logic（テスト側）**:
    *   `followMessageStreamMock` の呼び出し回数・引数 `from === null` を断言する。
    *   409 ケースは `mockRejectedValueOnce(new ApiError(409, "no active turn"))`。

#### [MODIFY] `features/web/web/src/App.tsx`
*   **Description**: 履歴取得後に実行中ターンへ follow する共通処理を追加し、`handleSelectSession` とディープリンクの `openSessionChat` から呼ぶ。送信中 follow ループと backoff／abort／`applyEvent` を可能な範囲で共有する。
*   **Technical Design**:
    ```typescript
    // Shared with send-path reconnect (001).
    const FOLLOW_BACKOFF_MS = [500, 1000, 2000] as const;

    // After history is on screen, attach live turn updates to a concrete assistant bubble.
    function ensureLiveAssistant(messages: ChatMessage[]): {
      messages: ChatMessage[];
      assistantID: string;
      addedPlaceholder: boolean;
    } {
      const last = messages[messages.length - 1];
      if (last?.role === "assistant") {
        return { messages, assistantID: last.id, addedPlaceholder: false };
      }
      const assistantID = `a-follow-${Date.now()}`;
      return {
        messages: [...messages, { id: assistantID, role: "assistant", content: "", tools: [] }],
        assistantID,
        addedPlaceholder: true,
      };
    }

    // Open-path follow: try events; 409 => quiet idle (no scary reconnect error).
    async function followActiveTurnAfterHistory(args: {
      sessID: string;
      workDir: string;
      history: ChatMessage[];
      signal: AbortSignal;
      applyEventFor: (assistantID: string) => (ev: StreamEvent) => void;
      onAuthLost: () => void;
    }): Promise<void> { /* see Logic */ }
    ```
*   **Logic**:
    1. **二重ストリーム禁止（REQ-R3）**  
       - `followActiveTurnAfterHistory` / 送信開始の直前に、既存 `abortRef.current?.abort()` し、新しい `AbortController` を `abortRef` に入れる。  
       - `resetChat` / WS 切替 / 別セッション選択は現行どおり abort する。
    2. **開封フロー（REQ-R1）** — `handleSelectSession` と `openSessionChat` の共通化:
       1. 選択セッションをセットし、履歴を `getSessionHistory` で取得。失敗時は現行どおりエラー表示して return。
       2. `activeWorkDirRef` / `cancelled`（effect 内）を確認。
       3. `const live = ensureLiveAssistant(history); setMessages(live.messages);`
       4. `setStreaming(true); lastEventIdRef.current = null;`
       5. `applyEvent` は送信時と同じ分岐（`text` / `tool_use` / `tool_result` / `result`+`computeContextUsage` / `error`）。対象 id は `live.assistantID`（REQ-R4）。
       6. `followMessageStream(sessID, workDir, null, handlers, signal)` を呼ぶ（`from` 初期は `null`）。
       7. **409（REQ-R2）**: エラーバナーを出さない。`setStreaming(false)`。`live.addedPlaceholder &&` プレースホルダが空のままなら messages から除去。履歴本文は維持。
       8. **一時失敗**: `FOLLOW_BACKOFF_MS` で再試行（最大 3）。最終失敗時のみ短いエラー（例: 「実行中ターンへの再接続に失敗しました」）。送信中専用文言は使わない。
       9. **`result` または abort**: `setStreaming(false)`。停止ボタンは既存 `handleCancelTurn`（`cancelTurn` + `abortRef.abort()`）で follow を打ち切る。
       10. ディープリンク: `openSessionChat` 成功後に同じ `followActiveTurnAfterHistory` を `await`（effect の `cancelled` ガードを維持）。
    3. **送信中 follow（001）との差分**  
       - 送信中パスの 409 は現状どおり履歴再取得＋「ストリームを再接続できませんでした（ターン終了済み）」でよい。  
       - 開封パスの 409 は静粛（上記）。共通化するなら `quietOn409: boolean` 引数で分岐する。
    4. **重複テキスト**  
       - 初回は `from=null`。履歴に未完了 assistant があり follow が同一本文を再送する場合は、統合／手動観測後に「プレースホルダ再利用時は last assistant の `content` を空にしてから follow」等を計画追記する（仕様の観測前提）。初期実装は `ensureLiveAssistant` の「末尾が assistant ならその id に追記」とする。
    5. **新規セッション作成直後**は実行中ターンが無い想定のため、開封 follow は呼ばない（一覧選択・ディープリンク開封に限定）。

### 2. 統合テスト（偽 agentd）

#### [NEW] `tests/integration/web/web_open_follow_test.go`
*   **Description**: Web バイナリ経由で「履歴のあと `/events`」が開封相当に使えることを偽 upstream で固定する（SPA の開封ロジック自体は Vitest。ここではプロキシ＋SSE 契約の回帰）。
*   **テストケース**:
    *   `TestWebOpenFollow_EventsSSEWhenActive`: 偽 agentd が `GET .../messages` で履歴 JSON、`GET .../events` で `text/event-stream`（`data: {"type":"text",...}` → `result`）を返す。認証付きクライアントが events を読み、本文に text が含まれる。
    *   `TestWebOpenFollow_Events409WhenIdle`: 偽 agentd が events で 409 を返す。クライアントが 409 を観測する。
*   **検証ポイント**: `Content-Type: text/event-stream`（成功時）、既存 keep-alive／notify ラッパを壊さないこと（短ストリームで十分）。
*   **Note**: フルブラウザでの「リロード相当」は Playwright 未導入のため本計画の対象外（仕様 2.3・先行計画 001 と同じ）。開封 UI は Vitest が証拠。

## Step-by-Step Implementation Guide

1. [x] **Failed-first: App 開封 follow 単体**
   *   Edit `features/web/web/src/App.test.tsx` to add cases 1–5 above; run `./scripts/process/build.sh` and confirm RED（`followMessageStream` not called on select / wrong 409 behavior）.
2. [x] **Implement open-path follow in App**
   *   Edit `features/web/web/src/App.tsx`: add `ensureLiveAssistant`, `followActiveTurnAfterHistory`（`quietOn409`）、wire `handleSelectSession` + `openSessionChat`; keep send-path reconnect behavior.
3. [x] **Green App tests**
   *   Re-run `./scripts/process/build.sh` until App / ChatView / sessions 単体がグリーン。
4. [x] **Failed-first: web_open_follow 統合**
   *   Add `tests/integration/web/web_open_follow_test.go`; run  
     `./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "web" --specify "WebOpenFollow"`  
     and confirm RED then implement fake upstream until GREEN.
5. [x] **Run Verification Plan**（下記）and fill 総合判定.
## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   **Log Verification**: `App.test.tsx` の開封 follow / 409 / ディープリンク / 既存 disconnect→follow・cancel がすべて PASS。

2. **Web Integration Tests**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebOpenFollow|WebChat|WebBinary|Skills|Workspace|WebPush"
   ```
   *   **Log Verification**: `WebOpenFollow_*` が events SSE / 409 を確認。既存 WebChat SSE・Push が失敗していないこと。

3. **agentd リグレッション（透過・履歴）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "agentd" --specify "Workspace|History|Discard|Proxy"
   ```
   *   **Log Verification**: `/events` は透過のまま。Flush／履歴 GET が落ちていないこと。

4. **E2E (Playwright)**:
   *   **本計画では追加しない。** `tests/e2e/` は基盤未導入。GUI の開封追従は Vitest（`App.test.tsx`）で代替する。理由: 仕様 2.3 および先行計画 `001-ChatUXImprovements` / `000-PushNotifyURLAndLaunchParams` と同じ。

### テスト項目設計のセルフレビュー（§8.4 / 計画テンプレの観点）

| # | 観点 | 本計画での扱い |
|---|------|----------------|
| 1 | 正常系 | 選択後 follow・ディープリンク後 follow・result で UI 更新 |
| 2 | 異常系 | 開封 409 静粛、一時失敗後の最終エラー、abort |
| 3 | 外部連携 | 統合で偽 agentd の `/messages` + `/events` |
| 4 | データ一貫性 | follow の `result.usage` → `computeContextUsage`（窓内のみ表示） |
| 5 | 状態遷移 | streaming true→result/409/abort で false。送信中パスと開封パスの競合なし |
| 6 | 設定 | `FOLLOW_BACKOFF_MS` を開封パスでも使用 |
| 7 | 副作用 | 空プレースホルダの 409 時除去。送信中 409 文言を開封に流用しない |

**セルフレビュー判定**: 上記がグリーンなら REQ-R1〜R4 の自動証拠として十分。実 Cursor 長ターン＋ブラウザリロードは Playwright 不在のため総合判定では条件付きとし、Vitest＋偽 agentd を主証拠とする。

### 総合判定プロセス（§9）

### 総合判定結果
**判定**: ⚠️ 条件付き確認完了

#### テスト結果サマリ
- build.sh: PASS
- integration web (WebOpenFollow|WebChat|WebBinary|Skills|Workspace|WebPush): PASS (10)
- integration agentd (Workspace|History|Discard|Proxy): PASS (1)

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | なし |
| 2 | 部分的なエラー | ✅ | ログに異常なし |
| 3 | 迂回処理による偽成功 | ✅ | App が開封後に followMessageStream を呼ぶことを Vitest で直接検証 |
| 4 | アダプタ・コンフィグ | ✅ | 統合は偽 agentd の `/events` SSE / 409 |
| 5 | テスト間依存 | ✅ | --specify 単独実行で成功 |
| 6 | カバレッジ妥当性 | ⚠️ | R1–R4 は単体＋統合。実ブラウザのリロード／長ターン追従は Playwright 未導入のため未カバー |
| 7 | 外部システム状態 | ✅ | ローカル bin/web + 偽 upstream |

#### 判定理由
自動証拠は要件を満たす。実 Cursor 長ターン＋ブラウザリロードの人手確認は再現レポート側の範囲。

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-push-notification/ideas/002-ReloadTurnFollow.md`
*   **更新内容**: 実装完了後、検証結果・重複テキスト観測の有無を短く追記（実装時）。計画時点では変更しない。

Far-knowledge: 実装完了・コミット境界で、開封時 follow を「送信中再接続と共有するが 409 は静粛」と記録する候補（`record-far-knowledge`）。003 ナビ仕様とは独立。
