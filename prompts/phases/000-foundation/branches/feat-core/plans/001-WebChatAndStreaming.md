# 001-WebChatAndStreaming

> **Source Specification**: [001-WebChatAndStreaming.md](../ideas/001-WebChatAndStreaming.md)

## Goal Description

`000-ModuleAndDirectoryArchitecture-Part3` で構築した `features/web`（簡易認証・`//go:embed` SPA 配信・`agentd` への透過プロキシ）の上に、モバイル Web UI からの対話機能を追加する。

1. 権限モード（`read-only` / `workspace-write` / `danger-full-access`）を指定した新規セッション作成。
2. メッセージ送信と `fetch` + `ReadableStream` による SSE ストリーミング表示（テキストデルタ、`tool_use` / `tool_result` 折りたたみブロック、エラー表示）。
3. 実行中ターンの割り込み（キャンセル）と待機状態への復帰。
4. 既存セッションの履歴復元と継続送信（Cursor CLI `--resume` 連携）。
5. ワークスペース切替時の `AbortController` による進行中ストリームの中断と表示分離。

## User Review Required

1. **arctic-tern CAWA の API 契約（調査済み・反映済み）**: `github.com/axsh/arctic-tern` (`v0.2.17-0.20261130002458-5909803b2a21`) の `client/v1` および `shared/libs/go/agentservice` を調査し、以下を確定した。
   - **セッション作成**: `POST /api/v1/sessions` — Body: `{"agent": "cursor", "work_dir": "...", "sandbox_mode": "read-only" | "workspace-write" | "danger-full-access"}`
   - **メッセージ送信（SSE）**: `POST /api/v1/sessions/{id}/messages` — Headers: `Content-Type: application/json`, `Accept: text/event-stream` — Body: `{"content": [{"type": "text", "text": "..."}]}`
   - **SSE イベント (`codingagent.StreamEvent`)**: `type` は `"text"` / `"tool_use"` / `"tool_result"` / `"tool_result_part"` / `"result"` / `"error"` / `"system"`。フィールドは `content`, `tool_name`, `tool_input`, `tool_call_id`, `usage`（`input_tokens`, `output_tokens`, `total_tokens` 等）。
   - **ターンキャンセル**: `POST /api/v1/sessions/{id}/cancel`（`200 OK`、セッション自体は閉じずに再利用可能）。
   - **会話履歴取得**: `arctic-tern` 本体には履歴取得の HTTP GET エンドポイントが存在しない（`POST /messages` のみ）。そのため、`DELETE` と同様に `features/agentd` の前段ハンドラとして **`GET /api/v1/sessions/{id}/messages?work_dir=<abs>`** を追加し、ワークスペース所属検証のうえで `rec.SessionDir` に永続化された履歴を返す構成とする。
2. **E2E テスト基盤の扱い（承認済み）**: `000-ModuleAndDirectoryArchitecture-Part3` の決定（User Review 4）を踏襲し、Playwright / Docker によるブラウザ E2E 基盤は導入しない。代わりに、フロントエンドの対話・DOM 状態遷移は Vitest（`@testing-library/react`）で検証し、`bin/web` ↔ `bin/agentd` ↔ fake `agent` CLI を貫通する実プロセス SSE ストリーミング・キャンセル・履歴復元は Go 統合テスト（`tests/integration/web/web_chat_test.go`）で検証する。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-C1: 新規セッション作成（エージェント既定 `cursor`、権限モード選択、作成後遷移・一覧反映） | Proposed Changes > `features/web/web/src/api/sessions.ts`、`components/NewSessionForm.tsx`、`App.tsx`、`App.test.tsx` |
| REQ-C2: メッセージ送信と SSE ストリーミング表示（逐次追記、完了遷移） | Proposed Changes > `features/web/web/src/api/sessions.ts`、`components/ChatView.tsx`、`ChatView.test.tsx`、`tests/integration/web/web_chat_test.go` |
| REQ-C3: ツール実行（`tool_use` / `tool_result`）の折りたたみ表示・エラー表示 | Proposed Changes > `features/web/web/src/components/ChatView.tsx`、`ChatView.test.tsx` |
| REQ-C4: 実行中ターンの割り込み（停止ボタン → キャンセル API → 待機状態復帰） | Proposed Changes > `features/web/web/src/api/sessions.ts`、`components/ChatView.tsx`、`ChatView.test.tsx`、`tests/integration/web/web_chat_test.go` |
| REQ-C5: 既存セッションの履歴表示と 2 ターン目継続送信 | Proposed Changes > `features/web/web/src/api/sessions.ts`、`components/ChatView.tsx`、`App.tsx`、`tests/integration/web/web_chat_test.go` |
| REQ-C6: ワークスペース切替時の `AbortController` 中断と表示分離 | Proposed Changes > `features/web/web/src/App.tsx`、`App.test.tsx` |
| REQ-CO1: 使用トークン量（Usage）の表示 | Proposed Changes > `features/web/web/src/components/ChatView.tsx`（ターン完了イベントに `usage` がある場合に表示） |
| REQ-CO2: 画面リロード後の実行中ターン再接続フォロー | 先送り（本計画では対象外。まず基本の送受信・キャンセル・履歴復元を安定させる） |
| 透過プロキシ方針の維持（`WriteTimeout` 無効化） | Proposed Changes > `features/web/main.go` |
| 検証シナリオ 1〜4 | Proposed Changes > `ChatView.test.tsx`、`App.test.tsx`、`tests/integration/web/web_chat_test.go` |

## Proposed Changes

依存関係順・テスト先行（TDD）で記述する。前提として `000-ModuleAndDirectoryArchitecture-Part3` が完了している状態を対象とする。

### 1. Backend (`features/agentd` & `features/web`)

#### [NEW] `features/agentd/internal/history/handler_test.go`
*   **Description**: `GET /api/v1/sessions/{id}/messages?work_dir=<abs>` の単体テスト。`work_dir` 欠落・相対パスで 400、他ワークスペース ID・存在しない ID で 404、`POST /messages` や他パスは次ハンドラへ透過、正常系で永続化された会話履歴 JSON 配列を返すことを検証する。

#### [NEW] `features/agentd/internal/history/handler.go`
*   **Description**: `arctic-tern` 本体に履歴取得 GET API が無いため、`agentd` の前段ハンドラで `GET /api/v1/sessions/{id}/messages?work_dir=<abs>` を提供する。`internal/discard` と同じワークスペース所属検証を行い、`rec.SessionDir` 配下の保存済みメッセージを JSON 配列で返す。

#### [MODIFY] `features/agentd/main.go`
*   **Description**: `history.Wrap` を `discard.Wrap` と同じく前段ハンドラチェーンに組み込む。

#### [MODIFY] `features/web/main.go`
*   **Description**: SSE の長時間ストリーミング接続がタイムアウトで切断されないよう、`http.Server` に `WriteTimeout` を設定しない（`WriteTimeout: 0`）ことを明示する。
*   **Technical Design**:
    ```go
    httpSrv := &http.Server{
        Addr:              cfg.ListenAddr,
        Handler:           mux,
        ReadHeaderTimeout: 10 * time.Second,
        WriteTimeout:      0, // disabled for long-lived SSE streams
    }
    ```
*   **Logic**: `ReadHeaderTimeout` のみ維持し、`WriteTimeout` は `0` とする。プロキシ層は Part3 の `FlushInterval = -1` をそのまま利用する。

---

### 2. Frontend API クライアント (`features/web/web/src/api/`)

#### [NEW] `features/web/web/src/api/sessions.test.ts`
*   **Description**: セッション作成・履歴取得・SSE ストリームパース・キャンセル API の単体テスト。
*   **Technical Design**:
    *   `fetch` を `vi.fn()` でモックし、以下を検証する。
        1. `createSession(workDir, { agent: "cursor", sandboxMode: "read-only" })` が `POST /api/v1/sessions` へ正しい JSON を送り、`SessionInfo` を返すこと。
        2. `getSessionHistory(id, workDir)` が履歴メッセージ配列を返すこと。
        3. `sendMessageStream(id, workDir, text, onEvent, signal)` が複数チャンクに分割された `data: {...}\n\n` SSE ストリームを逐次パースし、`text_delta` / `tool_use` / `tool_result` / `done` / `error` を `onEvent` に渡すこと。
        4. `signal.abort()` でストリーム読取りが中断され、`AbortError` として安全に終了すること。
        5. `cancelTurn(id, workDir)` がキャンセルエンドポイントを呼び出すこと。

#### [NEW] `features/web/web/src/api/sessions.ts`
*   **Description**: セッション作成・履歴取得・SSE メッセージ送信・ターンキャンセルの API クライアント。相対パスのみを使用する。
*   **Technical Design**:
    ```ts
    import { apiRequest, ApiError, SessionInfo } from "./client";

    export type SandboxMode = "read-only" | "workspace-write" | "danger-full-access";

    export type CreateSessionParams = {
      agent?: string; // defaults to "cursor"
      sandboxMode?: SandboxMode; // defaults to "read-only"
    };

    export type ChatMessage = {
      id: string;
      role: "user" | "assistant";
      content: string;
      tools?: ToolBlock[];
    };

    export type ToolBlock = {
      id: string;
      name: string;
      input?: string;
      output?: string;
      isError?: boolean;
    };

    export type TokenUsage = {
      inputTokens?: number;
      outputTokens?: number;
    };

    export type StreamEvent =
      | { type: "text"; content: string }
      | { type: "tool_use"; tool_call_id: string; tool_name: string; tool_input?: Record<string, unknown> }
      | { type: "tool_result"; tool_call_id: string; content: string }
      | { type: "result"; content?: string; usage?: TokenUsage }
      | { type: "error"; content: string }
      | { type: "system"; content?: string };

    export function createSession(workDir: string, params?: CreateSessionParams): Promise<SessionInfo>;
    export function getSessionHistory(id: string, workDir: string): Promise<ChatMessage[]>;
    export function sendMessageStream(
      id: string,
      workDir: string,
      message: string,
      onEvent: (ev: StreamEvent) => void,
      signal: AbortSignal,
    ): Promise<void>;
    export function cancelTurn(id: string): Promise<void>;
    ```
*   **Logic**:
    *   `createSession`: `POST /api/v1/sessions` に `{ agent: params?.agent ?? "cursor", work_dir: workDir, sandbox_mode: params?.sandboxMode ?? "read-only" }` を送信する。
    *   `getSessionHistory`: `GET /api/v1/sessions/${encodeURIComponent(id)}/messages?work_dir=${encodeURIComponent(workDir)}` を呼ぶ。
    *   `sendMessageStream`: `POST /api/v1/sessions/${encodeURIComponent(id)}/messages` に `Content-Type: application/json`、`Accept: text/event-stream`、Body `{"content": [{"type": "text", "text": message}]}` と `signal` を渡し、`response.body.getReader()` + `TextDecoder` で `\n\n` 区切りの SSE フレームをバッファリングしながらパースし、`data:` 行の JSON（`codingagent.StreamEvent`）を `onEvent` へ渡す。非 2xx は `ApiError` を投げる。
    *   `cancelTurn`: `POST /api/v1/sessions/${encodeURIComponent(id)}/cancel` を呼び、非 2xx は `ApiError` を投げる。

---

### 3. Frontend UI コンポーネント (`features/web/web/src/components/`)

#### [NEW] `features/web/web/src/components/ChatView.test.tsx`
*   **Description**: 対話画面（`ChatView`）の単体テスト。
*   **Technical Design**:
    *   検証ケース:
        1. **履歴表示**: `initialMessages` がユーザー／アシスタント別に描画されること。
        2. **SSE ストリーミング逐次表示 (REQ-C2)**: 入力欄（`data-testid="chat-input"`）に入力して送信（`data-testid="chat-send"`）すると、`text_delta` が逐次追記され、`done` 受信後に再び送信可能になること。
        3. **ツール実行ブロック (REQ-C3)**: `tool_use` / `tool_result` が `<details data-testid="tool-block">` として折りたたまれた状態で表示され、展開すると入出力が見えること。
        4. **エラー表示 (REQ-C3)**: `error` イベントまたはネットワーク例外時に `role="alert"` でエラーが表示され、入力状態へ戻ること。
        5. **実行中ターンのキャンセル (REQ-C4)**: ストリーミング中は送信ボタンが停止ボタン（`data-testid="chat-cancel"`）に変わり、クリックで `onCancel` が呼ばれて待機状態へ戻ること。
        6. **Usage 表示 (REQ-CO1)**: `done` イベントに `usage` が含まれる場合、`data-testid="chat-usage"` に表示されること。

#### [NEW] `features/web/web/src/components/ChatView.tsx`
*   **Description**: 選択中セッションの会話履歴・ストリーミング表示・ツール折りたたみ・送信／停止フォーム。
*   **Technical Design**:
    ```tsx
    export type ChatViewProps = {
      session: SessionInfo;
      messages: ChatMessage[];
      streaming: boolean;
      error: string | null;
      usage: TokenUsage | null;
      onSend: (text: string) => void;
      onCancel: () => void;
    };

    export function ChatView(props: ChatViewProps): JSX.Element;
    ```
*   **Logic**:
    *   `messages` を順に描画する。各メッセージの `tools` は `<details data-testid="tool-block">`（既定は折りたたみ）でツール名・入力・出力を表示する。
    *   `streaming === true` の間は送信ボタンの代わりに停止ボタン（`data-testid="chat-cancel"`）を表示し、`onCancel` を呼ぶ。
    *   `error !== null` の場合は `role="alert"` で表示する。
    *   `usage !== null` の場合は `data-testid="chat-usage"` にトークン数を表示する。

#### [NEW] `features/web/web/src/components/NewSessionForm.tsx`
*   **Description**: 権限モード（`read-only` / `workspace-write` / `danger-full-access`）を選択して新規セッションを作成するフォーム。
*   **Technical Design**:
    ```tsx
    export type NewSessionFormProps = {
      disabled: boolean;
      onCreate: (sandboxMode: SandboxMode) => void;
    };

    export function NewSessionForm(props: NewSessionFormProps): JSX.Element;
    ```
*   **Logic**:
    *   権限モードの `<select data-testid="sandbox-mode-select">`（既定 `read-only`）と作成ボタン（`data-testid="create-session-btn"`）を提供する。

#### [MODIFY] `features/web/web/src/App.test.tsx`
*   **Description**: 既存のワークスペース切替・破棄テストに加え、以下のシナリオを追加する。
*   **Technical Design**:
    1. 新規セッション作成（REQ-C1）: 権限モード選択 → 作成 → 一覧に追加され `ChatView` が開くこと。
    2. 既存セッション選択時の履歴取得と 2 ターン目送信（REQ-C5）。
    3. ストリーミング中のワークスペース切替（REQ-C6）: `ws-a` でストリーミング中に `ws-b` へ切り替えると、`AbortSignal.aborted === true` となり、`ws-b` の画面に `ws-a` のメッセージが残らないこと。

#### [MODIFY] `features/web/web/src/App.tsx`
*   **Description**: ワークスペース単位のセッション一覧に加え、新規セッション作成・選択中セッションの `ChatView` 表示・`AbortController` ライフサイクル管理を統合する。
*   **Technical Design**:
    *   `abortRef = useRef<AbortController | null>(null)` を保持する。
    *   ワークスペース切替時および別セッション選択時・アンマウント時に `abortRef.current?.abort()` を実行し、`messages`・`streaming`・`error`・`usage` をリセットする。

---

### 4. Integration Tests (`tests/integration/web/`)

#### [NEW] `tests/integration/web/web_chat_test.go`
*   **Description**: 実バイナリ `bin/web` + `bin/agentd` + fake `agent` CLI（`stream-json` を出力するテスト用スクリプト）を起動し、認証済み Cookie 経由でセッション作成・SSE ストリーミング・2 ターン目再開・キャンセルを貫通検証する。
*   **Technical Design**:
    ```go
    package web

    // TestWebChatStreamAndResume verifies:
    // 1. POST /api/v1/sessions (cursor, read-only) via bin/web
    // 2. POST message receives SSE text_delta and done events through the reverse proxy
    // 3. Second turn resumes the same session and history includes both turns
    func TestWebChatStreamAndResume(t *testing.T)

    // TestWebChatCancelRunningTurn verifies:
    // 1. A slow fake "agent" CLI streams an initial delta and waits
    // 2. Calling cancel via bin/web stops the running turn and closes the stream
    func TestWebChatCancelRunningTurn(t *testing.T)
    ```
*   **Logic**:
    *   `tests/integration/agentd/agentd_workspace_test.go` と同様に `bin/agentd` と `bin/web` を一時ポートで起動し、`POST /login` で認証 Cookie を取得する。
    *   fake `agent` CLI は `stream-json` 形式の JSONL を stdout に出力する（Part1 の fixture 形式に準拠）。

---

## Step-by-Step Implementation Guide

前提: `000-ModuleAndDirectoryArchitecture-Part3` が完了していること。

1. **Step 1【Red → Green】履歴取得ハンドラの追加 (`features/agentd/internal/history/`)**:
   *   `features/agentd/internal/history/handler_test.go` を先に書き、`handler.go` 実装と `features/agentd/main.go` への組み込みを行う。
   *   `./scripts/process/build.sh --skip-frontend` で通過を確認する。
2. **Step 2【Red】API クライアント単体テストの作成**:
   *   `features/web/web/src/api/sessions.test.ts` を作成し、`./scripts/process/build.sh` で失敗（未実装）を確認する。
3. **Step 2【Green】API クライアント実装**:
   *   `features/web/web/src/api/sessions.ts` を実装し、`./scripts/process/build.sh` で通過を確認する。
4. **Step 3【Red】UI コンポーネント単体テストの作成**:
   *   `features/web/web/src/components/ChatView.test.tsx` の作成および `features/web/web/src/App.test.tsx` へのケース追加を行い、`./scripts/process/build.sh` で失敗を確認する。
5. **Step 4【Green】UI コンポーネントと `App.tsx` の実装**:
   *   `features/web/web/src/components/ChatView.tsx`、`NewSessionForm.tsx` を作成し、`App.tsx` と `features/web/main.go`（`WriteTimeout: 0`）を更新する。
   *   `./scripts/process/build.sh` で全単体テスト通過と `bin/web` ビルド成功を確認する。
6. **Step 5【Red → Green】統合テストの作成と実行**:
   *   `tests/integration/web/web_chat_test.go` を作成し、Verification Plan のコマンドを実行して全テスト通過を確認する。
7. **Step 6（コミットと検証）**:
   *   論理単位でコミットし、Verification Plan の全コマンドおよび総合判定を実施する。

---

## Verification Plan

### Automated Verification

1. **Build & Unit Tests（Go ルート・フロントエンド・各 feature）**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   期待: `sessions.test.ts`、`ChatView.test.tsx`、`App.test.tsx` を含む全単体テストが通過し、`bin/agentd`・`bin/web` が生成される。

2. **Integration Tests（`web` 対話・SSE ストリーミング・キャンセル）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebChat"
   ```
   *   **Log Verification**: `bin/agentd` ログに `cursor` アダプタの起動失敗警告が出ていないこと、`bin/web` ログに認証トークンや Cookie 値が出力されていないこと。

3. **Regression Tests（`repo`・`agentd`）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo,agentd"
   ```

4. **E2E Tests について**:
   *   Playwright / Docker によるブラウザ E2E 基盤は `000-ModuleAndDirectoryArchitecture-Part3` の決定により未導入のため対象外とする。代わりに `tests/integration/web/web_chat_test.go` により `bin/web` + `bin/agentd` + fake `agent` CLI の実プロセス貫通テストを実施する。

### テスト項目設計セルフレビュー & 総合判定

*   **網羅性**: REQ-C1〜C6 および REQ-CO1 のすべてが単体テスト（Vitest）または統合テスト（Go）にマッピングされている。
*   **証拠の十分性**: SSE 逐次表示は分割チャンクを用いたストリームテストで、キャンセルは実行中の遅延 fake CLI を実際に中断する統合テストで検証する。
*   **迂回排除**: 統合テストでは実バイナリ `bin/web` と `bin/agentd` を認証 Cookie 付きで貫通させる。
*   **総合判定**: 上記 1〜3 のコマンドがすべて exit 0 で通過し、Log Verification に異常が無いことをもって完了と判定する。

---

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-core/ideas/001-WebChatAndStreaming.md`
*   **更新内容**: Step 0 で確定した `arctic-tern` CAWA の実際のエンドポイントパス・SSE イベント形式と仕様書 3.1 図に差分があれば反映する。
