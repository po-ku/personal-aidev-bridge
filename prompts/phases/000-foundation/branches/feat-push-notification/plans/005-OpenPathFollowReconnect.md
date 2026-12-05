# 005-OpenPathFollowReconnect

> **Source Specification**: [006-OpenPathFollowReconnect.md](../ideas/006-OpenPathFollowReconnect.md)

## Goal Description

開封時 follow（`followActiveTurnAfterHistory`）を送信中 follow と同じ再接続意味論に揃える。(1) 再試行で `lastEventIdRef` を `from` に渡して本文・ツールの重複を防ぐ。(2) `result` 無しの clean EOF を idle 扱いせず `FOLLOW_BACKOFF_MS` で再接続する。

## User Review Required

None.（Bugbot high 2件の修正方針は仕様 006 で確定。任意の共通ヘルパ化 REQ-FO1 は本計画では実装しない。）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-F1: 再試行で `from = lastEventIdRef`、重複なし | Proposed Changes > `App.tsx`（`followActiveTurnAfterHistory`）、`App.test.tsx` |
| REQ-F1: `from == null` 再試行時に履歴を消さない | Proposed Changes > `App.tsx`（baseline へ戻す。空クリアはしない） |
| REQ-F2: clean EOF + 未 result は backoff 再試行 | Proposed Changes > `App.tsx`（idle return 削除）、`App.test.tsx` |
| REQ-F2: 401 / 409 / abort / 最終エラーは現行維持 | Proposed Changes > `App.tsx` Logic |
| REQ-F3: 送信中 follow と offset / clean EOF 意味論を揃える | Proposed Changes > `App.tsx`（送信ループは変更しない。開封を寄せる） |
| REQ-FO1: 共通ヘルパ化 | 先送り（本計画では実装しない） |
| 制約: `/events` 契約変更・medium 件・Playwright | 対象外 |
| 検証シナリオ 1（offset・非重複） | Verification Plan + `App.test.tsx` |
| 検証シナリオ 2（clean EOF 再試行） | Verification Plan + `App.test.tsx` |
| 検証シナリオ 3（409 / 停止 / 切替回帰） | 既存 `App.test.tsx` ケースのグリーン維持 |

## Proposed Changes

依存関係順・テスト先行（TDD）。Go / API / `followMessageStream` シグネチャは変更しない。

### 1. 開封時 follow 再接続（フロント）

既存定数・型（変更しない。再掲）:

```typescript
const FOLLOW_BACKOFF_MS = [500, 1000, 2000];

// followMessageStream 第3引数（sessions.ts）
export async function followMessageStream(
  id: string,
  workDir: string,
  from: number | null,
  handlers: OnEventCompat,
  signal: AbortSignal,
): Promise<void>;

// StreamHandlers（sessions.ts）— onLogicalEventId は SSE の `id:` 行から呼ぶ
export type StreamHandlers = {
  onEvent: (ev: StreamEvent) => void;
  onLogicalEventId?: (id: number) => void;
};
```

#### [MODIFY] `features/web/web/src/App.test.tsx`
*   **Description**: 開封時 follow の offset 再接続・clean EOF 再試行を失敗ファーストで追加する。既存の「初回 `from === null`」「409 静粛」「送信中 disconnect→follow」は回帰として残す。
*   **ケース（必須・新規）**:
    1. **途中イベント → reject → `from` 付き再 follow・本文非重複**  
       - 履歴末尾 assistant が `content: "partial "`。  
       - 1 回目の `followMessageStream`: `from === null`。`onLogicalEventId(42)` → `onEvent({ type: "text", content: "live" })` → `throw new TypeError("network down")`。  
       - 2 回目: 第3引数 `from === 42`。`onEvent({ type: "text", content: " more" })` → `result`。  
       - DOM: `partial live more` が1回。`partial live live` や二重 `partial` が無いこと。  
       - backoff 待ちがあるため `waitFor` / `findByText` の timeout は送信中 reconnect と同様に余裕を見る（目安 3000ms）。
    2. **result 無し clean EOF → 再 follow**  
       - 1 回目: `onLogicalEventId(7)` → `onEvent(text "chunk")` → **resolve（result 無し）**。  
       - 即座に `chat-cancel` が消えて idle にならないこと（再試行前に streaming が終わるのは不可）。  
       - 2 回目: `from === 7`、`result` を返す。完了後は `chat-cancel` 無し・短い最終エラー無し。  
       - 本文が `chunk` の重複にならないこと。
    3. **（任意補強）`from == null` の再試行で履歴を消さない**  
       - 1 回目: logical id 無しで text `"live"` だけ出して reject。  
       - 2 回目: `from === null`。再試行直前に履歴由来の `"partial "` が DOM から消えない（送信中の `content: ""` クリアを開封にコピーしないことの証拠）。2 回目が先頭から replay する場合は、baseline 復帰後に追記されるため `"partial "` は1回のまま。
*   **Logic（テスト側）**:
    *   `followMessageStreamMock.mockImplementationOnce` を2段（または3段）チェーンする。  
    *   handlers は既存 `asHandlers` 経由。`onLogicalEventId` がある場合は必ず呼ぶ（offset 断言の前提）。  
    *   既存ケース「follows an active turn…」「stays quiet when … 409」「reconnects via follow after … disconnect」は消さない。初回 open の `from === null` 断言は維持してよい。

#### [MODIFY] `features/web/web/src/App.tsx`
*   **Description**: `followActiveTurnAfterHistory` の follow ループだけを送信中経路に揃える。`handleSendMessage` は本計画で変更しない。
*   **Technical Design**（擬似コード。実装はこの構造に合わせる）:
    ```typescript
    async function followActiveTurnAfterHistory(
      sessID: string,
      workDir: string,
      history: ChatMessage[],
    ): Promise<void> {
      const live = ensureLiveAssistant(history);
      setMessages(live.messages);
      setStreaming(true);
      lastEventIdRef.current = null;

      abortRef.current?.abort();
      const ac = new AbortController();
      abortRef.current = ac;

      // Baseline after history+placeholder; used when retrying with from==null.
      const baselineMessages = live.messages;

      let sawResult = false;
      const handlers: StreamHandlers = {
        onEvent: makeApplyEvent(live.assistantID, () => {
          sawResult = true;
        }),
        onLogicalEventId: (id) => {
          lastEventIdRef.current = id;
        },
      };

      const sleep = (ms: number) =>
        new Promise<void>((resolve) => {
          window.setTimeout(resolve, ms);
        });

      try {
        for (let attempt = 0; attempt < FOLLOW_BACKOFF_MS.length; attempt++) {
          if (ac.signal.aborted || sawResult) {
            return;
          }
          if (attempt > 0) {
            await sleep(FOLLOW_BACKOFF_MS[attempt]);
            if (ac.signal.aborted || sawResult) {
              return;
            }
          }

          const from = lastEventIdRef.current;
          // Open-path: never wipe assistant to empty (would drop history text).
          // Only restore pre-live baseline when replaying from the start.
          if (attempt > 0 && from == null) {
            setMessages(baselineMessages);
          }

          try {
            await followMessageStream(sessID, workDir, from, handlers, ac.signal);
            if (sawResult || ac.signal.aborted) {
              return;
            }
            // Clean EOF without result: continue backoff loop (do NOT return idle).
            console.debug("open-path follow ended without result; retrying", { attempt, from });
          } catch (err) {
            if (ac.signal.aborted) {
              return;
            }
            if (err instanceof ApiError && err.status === 401) {
              setState({ kind: "login" });
              return;
            }
            if (err instanceof ApiError && err.status === 409) {
              setMessages(history);
              return;
            }
            console.debug("open-path follow failed", { attempt, err });
          }
        }
        if (!sawResult && !ac.signal.aborted) {
          setChatError("実行中ターンへの再接続に失敗しました");
        }
      } finally {
        if (abortRef.current === ac) {
          abortRef.current = null;
          setStreaming(false);
        }
      }
    }
    ```
*   **Logic**:
    1. **REQ-F1（offset）**  
       - 各 attempt で `const from = lastEventIdRef.current` を取り、`followMessageStream(sessID, workDir, from, ...)` に渡す。  
       - 初回は `lastEventIdRef` を `null` にリセットした直後なので `from === null`。  
       - `onLogicalEventId` は現行どおり `lastEventIdRef.current = id`。
    2. **REQ-F1（非重複 / 履歴保護）**  
       - `from != null` の再試行: サーバが未受信分のみ返す前提で `makeApplyEvent` の追記を継続（クリアしない）。  
       - `attempt > 0 && from == null`: 送信中の `content: ""` / `tools: []` クリアは**使わない**。代わりに `setMessages(baselineMessages)`（`ensureLiveAssistant` 直後のスナップショット）へ戻してから再 follow する。履歴由来の assistant 文を消さない。  
       - 409 時の `setMessages(history)` は現行維持。
    3. **REQ-F2（clean EOF）**  
       - 削除するコード: `followMessageStream` 成功後の  
         `// Stream ended without result: treat as idle.` に続く即 `return`。  
       - 成功かつ `!sawResult && !aborted` のときは catch せずループ継続（次の `attempt` で backoff sleep → 再 follow）。  
       - 全 attempt 終了後も `!sawResult` なら既存文言「実行中ターンへの再接続に失敗しました」。
    4. **REQ-F2（その他分岐）**  
       - abort / 401 → login / 409 静粛は現行のまま。  
       - `FOLLOW_BACKOFF_MS` の長さ・`attempt > 0` 時の sleep タイミングは現行開封ループを維持（送信中は attempt 0 でも sleep するが、本計画では開封の sleep 表は変えない。揃えるなら REQ-FO1 で）。
    5. **REQ-F3**  
       - offset 渡しと「result 無し終了 → 再試行」の意味論を送信中に合わせる。  
       - `handleSendMessage` の HTTP エラー→follow（Bugbot medium）は触らない。
    6. **REQ-FO1**  
       - 共通ヘルパ抽出はしない。

### 2. 統合テスト

#### （新規ファイルなし）`tests/integration/web/web_open_follow_test.go`
*   **Description**: SPA の再接続ロジックは Vitest が主証拠。既存の偽 agentd `/events` SSE・409 契約を回帰として Verification Plan で再実行するだけ。  
*   **理由**: クライアントの `from` クエリ組み立ては `sessions.ts` / 既存 `sessions.test.ts` がカバー。本バグは `App.tsx` が `null` 固定・early return していることが原因で、バイナリ契約の追加は不要。

## Step-by-Step Implementation Guide

1. [x] **Failed-first: App 開封 reconnect 単体**
   *   Edit `features/web/web/src/App.test.tsx` to add 必須ケース 1（offset・非重複）と 2（clean EOF 再試行）。任意ケース 3 も推奨。  
   *   Run `./scripts/process/build.sh` and confirm RED（2 回目が `from === null` のまま／1 回 resolve で idle／本文重複など）。
2. [x] **Implement open-path reconnect in App**
   *   Edit `features/web/web/src/App.tsx` `followActiveTurnAfterHistory`:  
     - `from = lastEventIdRef.current` を渡す。  
     - clean EOF の即 return を削除しループ継続。  
     - `attempt > 0 && from == null` で `baselineMessages` に戻す（空クリア禁止）。
3. [x] **Green App tests**
   *   Re-run `./scripts/process/build.sh` until 新規＋既存 App / sessions 単体がグリーン。
4. [x] **Run Verification Plan**（下記）and fill 総合判定結果。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   **Log Verification**: 新規 open-path reconnect 2〜3 ケース、既存開封 follow / 409 / ディープリンク follow、送信中 disconnect→follow・cancel がすべて PASS。

2. **Web Integration Tests**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebOpenFollow|WebChat|WebBinary|Skills|Workspace|WebPush"
   ```
   *   **Log Verification**: `WebOpenFollow_*` の SSE / 409 が落ちないこと。WebChat / Push 回帰なし。

3. **agentd リグレッション（透過・履歴）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "agentd" --specify "Workspace|History|Discard|Proxy"
   ```
   *   **Log Verification**: `/events` 透過・履歴 GET が失敗していないこと。

4. **E2E (Playwright)**:
   *   **本計画では追加しない。** 仕様 006 §2.3 および先行計画 002 と同じく `tests/e2e/` 基盤未導入。開封時 reconnect の GUI 証拠は Vitest（`App.test.tsx`）とする。

### テスト項目設計のセルフレビュー（§8.3 / §8.4）

| # | 観点 | 本計画での扱い |
|---|------|----------------|
| 1 | 正常系 | offset 付き再 follow で続きだけ追記・result 完了 |
| 2 | 異常系 | network reject 後の再試行、全失敗時エラー、409 静粛維持 |
| 3 | 外部連携 | 統合で既存偽 agentd `/events` 契約を回帰 |
| 4 | データ一貫性 | `from` と DOM 本文の非重複。baseline 復帰で履歴保持 |
| 5 | 状態遷移 | clean EOF 後も streaming 継続→result で false。abort で打ち切り |
| 6 | 設定 | `FOLLOW_BACKOFF_MS` を開封パスで継続使用 |
| 7 | 副作用 | 送信中の空クリアを開封に持ち込まない。送信パス未変更 |

**§8.4 セルフレビュー**:
1. **網羅性**: F1（from・非重複・履歴保護）と F2（clean EOF 再試行）を単体で直接断言。F3 は送信中既存テストのグリーンで担保。足りない実ブラウザ長ターンは Playwright 不在のため総合判定で条件付き。  
2. **証拠の十分性**: 2 回目呼び出しの第3引数と DOM 文字列を確認（「エラーが出ない」だけにしない）。  
3. **迂回排除**: `followMessageStreamMock` の引数を直接検証し、別経路の成功で誤魔化せない。  
4. **依存関係**: 単体グリーン後に統合回帰。統合は契約回帰であり SPA 再接続の代替ではない。

### 総合判定プロセス（§9）

### 総合判定結果
**判定**: ⚠️ 条件付き確認完了

#### テスト結果サマリ
- build.sh: PASS（新規 open-path reconnect 3 + 既存 App 単体含む）
- integration web (WebOpenFollow|WebChat|WebBinary|Skills|Workspace|WebPush): PASS (10)
- integration agentd (Workspace|History|Discard|Proxy): PASS (1)

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | なし |
| 2 | 部分的なエラー | ✅ | ログに異常なし |
| 3 | 迂回処理による偽成功 | ✅ | `followMessageStream` の第3引数 `from` と DOM 本文を Vitest で直接検証 |
| 4 | アダプタ・コンフィグ | ✅ | 統合は偽 agentd の既存 `/events` 契約 |
| 5 | テスト間依存 | ✅ | --specify 単独実行で成功 |
| 6 | カバレッジ妥当性 | ⚠️ | F1/F2 は単体でカバー。実ブラウザ長ターン＋プロキシ clean EOF は Playwright 未導入 |
| 7 | 外部システム状態 | ✅ | ローカル bin/web + 偽 upstream |

#### 判定理由
自動証拠は REQ-F1〜F3 を満たす。実ブラウザでの長ターン切断は Playwright 不在のため条件付き。

## Documentation

`prompts/specifications` はリポジトリに存在しないため更新対象なし。

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-push-notification/ideas/006-OpenPathFollowReconnect.md`
*   **更新内容**: 実装完了後、Verification 結果（build / 統合の合否）を短く追記する。計画時点では変更しない。

Far-knowledge: 実装完了・コミット境界で「開封時 follow も送信中と同様に `from` + clean EOF 再接続」を `record-far-knowledge` 候補にする（既存 web-push / open-follow 知識の追記）。
