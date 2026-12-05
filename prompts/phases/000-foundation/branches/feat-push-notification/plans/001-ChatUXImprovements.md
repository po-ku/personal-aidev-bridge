# 001-ChatUXImprovements

> **Source Specification**: [001-ChatUXImprovements.md](../ideas/001-ChatUXImprovements.md)

## Goal Description

Web チャットに次を追加する。(1) 応答末尾のコンテキスト使用率**概算**（`input + cacheRead` / 既定 200k、「概算」注記）(2) SSE keep-alive と `GET .../events` による不意切断復旧 (3) 行頭 `/` のスキルサジェストと `GET /api/web/skills` (4) 送信／停止ボタンの大型化。

## User Review Required

None.（仕様承認済み。方針 A・再接続範囲は backlog 決着済み）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-U1: 概算 context 使用率を応答末尾に表示 | Proposed Changes > `contextUsage.ts`、`sessions.ts`、`App.tsx`、`ChatView.tsx` |
| REQ-S1: SSE keep-alive（本文非表示） | Proposed Changes > `features/web/internal/server/handler.go`（SSE body ラッパ） |
| REQ-S2: 不意切断時 `GET .../events?from=` 再接続 | Proposed Changes > `sessions.ts`、`App.tsx` |
| REQ-K1: 行頭 `/` スキルサジェスト | Proposed Changes > `ChatView.tsx` / `SkillSuggest`、`skills.ts` |
| REQ-K2: `GET /api/web/skills?work_dir=` | Proposed Changes > `features/web/internal/skills/` |
| REQ-B1: 送信／停止ボタン大型化 | Proposed Changes > `styles.css`、`ChatView.tsx` |
| REQ-SO1 / REQ-KO1 | 先送り（任意。本計画では実装しない） |
| 検証シナリオ 1〜4 | Verification Plan + 単体／統合テスト |

## Proposed Changes

依存関係順・テスト先行（TDD）。`_test` を各実装の直前に置く。

### 1. コンテキスト使用率概算（フロント）

#### [NEW] `features/web/web/src/contextUsage.ts`
*   **Description**: 概算％の純関数と既定ウィンドウ。
*   **Technical Design**:
    ```typescript
    export const DEFAULT_CONTEXT_WINDOW = 200_000;

    export type ContextUsageView = {
      percent: number; // 0.. 整数。window 超過時は 100 超えて
      used: number;
      window: number;
    };

    export function computeContextUsage(
      usage: { input_tokens?: number; cached_input_tokens?: number } | null | undefined,
      window: number = DEFAULT_CONTEXT_WINDOW,
    ): ContextUsageView | null {
      if (!usage || window <= 0) return null;
      const used = (usage.input_tokens ?? 0) + (usage.cached_input_tokens ?? 0);
      const percent = Math.round((used / window) * 100);
      return { percent, used, window };
    }

    export function formatContextUsage(view: ContextUsageView): string {
      return `概算 context: ${view.percent}% (${view.used.toLocaleString("en-US")} / ${view.window.toLocaleString("en-US")})`;
    }
    ```
*   **Logic**:
    1. 分子 = `input_tokens + cached_input_tokens`（欠落は 0）。
    2. `window <= 0` または `usage` 無し → `null`（非表示）。
    3. 表示文字列は必ず「概算」で始める。

#### [NEW] `features/web/web/src/contextUsage.test.ts`
*   **ケース**:
    | usage | window | want |
    | --- | --- | --- |
    | `{input_tokens:4, cached_input_tokens:96}` | 100 | `{percent:100, used:100, window:100}` |
    | `{input_tokens:50}` | 200 | `{percent:25, used:50, window:200}` |
    | `null` | 200000 | `null` |
    | `{}` | 200000 | `{percent:0, used:0, window:200000}` |
    | `{input_tokens:1}` | 0 | `null` |
*   `formatContextUsage` が `概算 context:` で始まること。

#### [MODIFY] `features/web/web/src/api/sessions.ts`
*   **Description**: usage 型と SSE パース、Follow クライアント、イベント id 追跡。
*   **Technical Design**:
    ```typescript
    export type TokenUsage = {
      input_tokens?: number;
      output_tokens?: number;
      total_tokens?: number;
      cached_input_tokens?: number;
      cache_creation_input_tokens?: number;
    };

    export type ChatMessage = {
      id: string;
      role: "user" | "assistant";
      content: string;
      tools?: ToolBlock[];
      contextUsage?: { percent: number; used: number; window: number };
    };

    export type StreamEvent =
      | { type: "text"; content: string }
      | { type: "tool_use"; tool_call_id: string; tool_name: string; tool_input?: Record<string, unknown> }
      | { type: "tool_result"; tool_call_id: string; content: string }
      | { type: "result"; content?: string; usage?: TokenUsage }
      | { type: "error"; content: string }
      | { type: "system"; content?: string }
      | { type: "progress"; content?: string }; // 本文表示しない

    export type StreamHandlers = {
      onEvent: (ev: StreamEvent) => void;
      onLogicalEventId?: (id: number) => void; // SSE id: 行
    };

    // followMessageStream: GET /api/v1/sessions/{id}/events?from={from}
    // Accept: text/event-stream。work_dir クエリは付けてよいが arctic-tern は未使用。
    export async function followMessageStream(
      id: string,
      workDir: string,
      from: number | null,
      handlers: StreamHandlers,
      signal: AbortSignal,
    ): Promise<void>;
    ```
*   **Logic**:
    1. `emitSSEFrame` を拡張: フレーム内の `id: <n>` をパースし、`onLogicalEventId(n)` を呼ぶ。`data:` が無い comment のみフレームは無視。
    2. `sendMessageStream` も `StreamHandlers`（または互換オーバーロード）で `onLogicalEventId` を受け取れるようにする。
    3. `followMessageStream`: `from == null` なら `from` クエリ省略。`from != null` なら `?from=${from}`（arctic-tern: 最後に受信した index を渡し、サーバはその次から送る）。
    4. 非 2xx は `ApiError`。409 本文に `no active turn` がありうる。

#### [MODIFY] `features/web/web/src/api/sessions.test.ts`
*   cache 付き usage のパース、`id:` 行のコールバック、`followMessageStream` の URL／再パースを追加。

#### [MODIFY] `features/web/web/src/App.tsx`
*   **Logic（REQ-U1 + REQ-S2）**:
    1. `applyEvent` の `result` 分岐で `computeContextUsage(ev.usage)` を計算し、当該 `assistantID` の `contextUsage` にセット。既存 `setUsage(ev.usage)` は維持。
    2. ストリーム中 `lastEventIdRef` を `onLogicalEventId` で更新。
    3. `sendMessageStream` が **Abort 以外**で失敗、または正常終了前に接続が切れたとみなせる場合（ネットワーク `TypeError` / 途中 EOF で `result` 未受信）:
       - 最大 3 回、backoff 500ms → 1s → 2s で `followMessageStream(sessID, workDir, lastEventIdRef.current, ...)`。
       - `from == null` で再接続する場合は、重複防止のため当該アシスタントの `content` と `tools` を空にリセットしてからイベント適用。
       - 409 → `getSessionHistory` で履歴を載せ直し、`streaming` を false。エラー文言は短くてよい。
       - `handleCancelTurn` の abort では再接続しない（既存どおり abort 後 return）。
    4. `progress` / 未知 type は表示しない（分岐なしで無視）。

#### [MODIFY] `features/web/web/src/components/ChatView.tsx`
*   アシスタント記事で `m.contextUsage` があるとき、本文の下に:
    ```tsx
    <p data-testid="chat-context-usage">{formatContextUsage(m.contextUsage)}</p>
    ```
*   送信／停止ボタンに `className="chat-action"`（または `chat-send` / `chat-cancel`）を付与。

#### [MODIFY] `features/web/web/src/components/ChatView.test.tsx`
*   `contextUsage` 付きメッセージで `chat-context-usage` が「概算」を含むこと。
*   送信ボタンが `chat-action`（または相当 class）を持つこと。

---

### 2. SSE keep-alive（web プロキシ）

#### [MODIFY] `features/web/internal/server/handler_test.go`
*   **Description**: keep-alive ラッパの単体。上流が無音のまま一定時間経つと、下流 Body に `: ping` を含むフレームが読めること。上流がデータを流している間は不要な ping が増えすぎないこと（任意アサーション）。
*   既存の Push 監視テストが壊れないこと（`result` 検知は維持）。

#### [MODIFY] `features/web/internal/server/handler.go`
*   **Description**: `ModifyResponse` で SSE ボディを keep-alive 対応でラップ。
*   **Technical Design**:
    *   対象: `POST .../messages`（既存 notify ラップ）および `GET .../events`（Follow）。
    *   定数 `sseKeepAliveInterval = 15 * time.Second`。
    *   実装方針（pipe + 2 goroutine）:
        1. `io.Pipe` の Writer へ、上流 `ReadCloser` をコピーする goroutine（コピー時に `lastActivity` 更新）。
        2. 別 ticker goroutine が `sseKeepAliveInterval` ごとに、直前間隔でバイトが無ければ `: ping\n\n` を Pipe Writer へ書く。
        3. 上流 EOF / エラーで両 goroutine 終了、Pipe クローズ。
        4. `resp.Body` を Pipe Reader（＋ upstream Close 連携）に差し替え。既存 `sseNotifyReader` は **その外側または内側**に合成し、`result`/`error` 検知を維持（notify は POST messages のみ）。
*   **Logic**: クライアントは comment を表示しない（既存 `emitSSEFrame` が `data:` 無しを無視）。Flusher は ReverseProxy の転送側に任せる（Body に書いたバイトがすぐ流れるよう `FlushInterval=-1` は既存のまま）。

---

### 3. スキル一覧 API

#### [NEW] `features/web/internal/skills/list_test.go`
*   一時ディレクトリに `.cursor/skills/foo/SKILL.md`（frontmatter `description: Foo skill`）と `bar/SKILL.md`（description 無し・`# Bar` 見出し）を用意。
*   `List(workDir)` が name/description を返す。`workDir` 相対・`..` トラバーサルでエラー。skills 無しは空スライス。

#### [NEW] `features/web/internal/skills/list.go`
*   **Technical Design**:
    ```go
    package skills

    type Skill struct {
        Name        string `json:"name"`
        Description string `json:"description"`
    }

    // List returns skills under workDir/.cursor/skills/*/SKILL.md.
    // workDir must be absolute; returns error if not.
    func List(workDir string) ([]Skill, error)
    ```
*   **Logic**:
    1. `filepath.Abs` / `Clean` 後、絶対パスでなければ error。
    2. `skillsDir = Join(workDir, ".cursor", "skills")`。欠落は `[]Skill{}, nil`。
    3. 直下のサブディレクトリのみ。各 `SKILL.md` を読み、YAML frontmatter の `description`（単行、または `>-` / `|` の簡易継続行）を採用。無ければ最初の `# ` 見出し。どちらも無ければ description 空。
    4. `Name` はディレクトリ名。名前順ソート。

#### [NEW] `features/web/internal/skills/handler_test.go` / `handler.go`
*   `GET /api/web/skills?work_dir=<abs>` → 200 JSON 配列。
*   `work_dir` 欠落・相対 → 400。Method その他 → 405。

#### [MODIFY] `features/web/main.go`
*   `mux.Handle("/api/web/skills", guard.Middleware(skills.NewHandler()))` を追加。

#### [MODIFY] `tests/integration/web/web_skills_test.go`（NEW）
*   web + 一時 work_dir にスキル 1 件を置き、認証付き `GET /api/web/skills?work_dir=` が name/description を返すこと。

---

### 4. スキルサジェスト UI

#### [NEW] `features/web/web/src/api/skills.ts` / `skills.test.ts`
    ```typescript
    export type SkillInfo = { name: string; description: string };
    export async function listSkills(workDir: string): Promise<SkillInfo[]> {
      return apiRequest(`/api/web/skills?work_dir=${encodeURIComponent(workDir)}`);
    }
    ```

#### [MODIFY] `features/web/web/src/components/ChatView.tsx`（および必要なら NEW `SkillSuggest.tsx`）
*   **Props 追加**: `workDir: string`（親 `App` から渡す）。
*   **Logic（REQ-K1）**:
    1. textarea の値から「キャレット行」を求める（簡易: 末尾行＝入力中の行として扱い、キャレット位置 API が取れるならそれに従う。初期実装は **最終行** を現在行としても可だが、仕様は行頭なので、可能なら `selectionStart` から行を算出する）。
    2. 現在行が `/` で始まるとき `query = 行.slice(1)`。スキル一覧を lazy fetch（未取得時）。`name` の前方一致（大小無視）でフィルタ。
    3. 候補 UI: `data-testid="skill-suggest"` のリスト。各項目 `data-testid="skill-suggest-item"`、表示は `name` + description 短縮。
    4. 選択で現在行を `/${name}` に置換（他行は維持）。Esc または行頭が `/` でなくなったら閉じる。
    5. REQ-KO1（↑↓ Enter）は本計画では任意・未実装でよい。クリック選択は Must。

#### [MODIFY] `ChatView.test.tsx`
*   `/` 入力でサジェスト表示、フィルタ、選択で挿入、をモック `listSkills` で検証。

#### [MODIFY] `App.tsx`
*   `ChatView` に `workDir={state.workDir}` を渡す（chat 状態のとき）。

---

### 5. 送信ボタン大型化

#### [MODIFY] `features/web/web/src/styles.css`
    ```css
    .chat-action {
      min-height: 44px;
      min-width: 88px;
      padding: 0.75rem 1.25rem;
      font: inherit;
      font-size: 1.05rem;
    }
    ```
*   `chat-send` / `chat-cancel` の両方に `.chat-action` を付与（ChatView）。

---

## Step-by-Step Implementation Guide

1. [x] **Failed-first: contextUsage**
   *   `contextUsage.test.ts` を追加して失敗させ、`contextUsage.ts` を実装してグリーン。
2. [x] **Failed-first: TokenUsage / SSE id / follow クライアント**
   *   `sessions.test.ts` を拡張（失敗）→ `sessions.ts` を実装。
3. [x] **Failed-first: ChatView 末尾使用率 + 大型ボタン class**
   *   `ChatView.test.tsx` 更新 → `ChatView.tsx` / `styles.css`。
4. [x] **App に contextUsage 適用**
   *   `App.test.tsx` に result.usage（cache 込み）で末尾メタが付くケースを追加 → `App.tsx`。
5. [x] **Failed-first: skills List + Handler**
   *   Go 単体レッド → `list.go` / `handler.go` → `main.go` 配線。
6. [x] **統合: web_skills_test.go**
   *   レッド確認後にグリーン。
7. [x] **Failed-first: フロント skills API + サジェスト UI**
   *   `skills.test.ts` / `ChatView.test.tsx` → 実装。`App` から `workDir` を渡す。
8. [x] **Failed-first: SSE keep-alive**
   *   `handler_test.go` で無音上流に対する ping 検出 → `handler.go` 実装。既存 notify テストを再実行。
9. [x] **App follow 再接続**
   *   `App.test.tsx` で「初回 stream が network 失敗 → follow がイベントを返す」モックシナリオを追加 → `App.tsx` の再接続ループ。キャンセル abort では follow しないことを断言。
10. [x] **Verification Plan を実行**（下記）。成功後に総合判定を記入。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **Web Integration Tests**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary|Skills|Workspace|WebPush"
   ```
   *   **Log Verification**: skills レスポンス 200、既存 chat SSE / push が失敗していないこと。keep-alive 単体は Go unit 側。

3. **agentd リグレッション（Follow 透過）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "agentd" --specify "Workspace|History|Discard|Proxy"
   ```
   *   `/events` は agentd 透過のため新規必須ケースは無し。プロキシ Flush 既存を確認。

4. **E2E (Playwright)**:
   *   **本計画では追加しない。** `tests/e2e/` は `.gitkeep` のみで Playwright 基盤が未導入のため。GUI 変更の自動検証は Vitest（`ChatView` / `App` / `sessions`）と Go 統合（skills / web chat）で代替する。理由: 先行計画 `000-PushNotifyURLAndLaunchParams` と同様。

### テスト項目設計のセルフレビュー（§11）

| # | 観点 | 本計画での扱い |
|---|------|----------------|
| 1 | 正常系 | 概算表示・skills 一覧・`/` 挿入・keep-alive ping・follow 再接続の各テスト |
| 2 | 異常系 | usage 欠落非表示、work_dir 相対 400、follow 409→履歴、abort で非再接続 |
| 3 | 外部連携 | skills は実 FS、統合で web バイナリ経由 GET |
| 4 | データ一貫性 | usage フィールドが UI メタと一致 |
| 5 | 状態遷移 | streaming 中切断→再接続→完了で streaming false |
| 6 | 設定 | `DEFAULT_CONTEXT_WINDOW=200000` |
| 7 | 副作用 | keep-alive が notify の result 検知を壊さない |

**セルフレビュー判定**: 上記がグリーンなら REQ-U1/S1/S2/K1/K2/B1 の自動証拠として十分。IDE 同一％は仕様対象外のため未検証でよい。

### 総合判定プロセス（§12）

全自動テスト成功後、計画書または再現レポートに次を記入する:

```markdown
### 総合判定結果
**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- build.sh: PASS
- integration web (WebChat|WebBinary|Skills|Workspace|WebPush): PASS (8)
- integration agentd (Workspace|History|Discard|Proxy): PASS

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | なし |
| 2 | 部分的なエラー | ✅ | ログに異常なし |
| 3 | 迂回処理による偽成功 | ✅ | follow は App が followMessageStream を呼ぶ経路をモック検証 |
| 4 | アダプタ・コンフィグ | ✅ | `/api/web/skills` を統合テストで直接ヒット |
| 5 | テスト間依存 | ✅ | カテゴリ指定の単独実行で成功 |
| 6 | カバレッジ妥当性 | ✅ | U1/S1/S2/K1/K2/B1 に単体または統合あり |
| 7 | 外部システム状態 | ✅ | ローカル fake agentd / 一時 FS |
```

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-push-notification/ideas/001-ChatUXImprovements.md`
*   実装完了後、チェックや追随メモが必要なら追記（実装時）。計画時点では仕様は方針 A 反映済み。

Far-knowledge: 実装完了・コミット境界で `record-far-knowledge`（skills API・SSE keep-alive / events 再接続がアーキテクチャ信号に該当しうる）。
