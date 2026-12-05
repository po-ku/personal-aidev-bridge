# 001: モバイル Web UI 対話機能（セッション作成・SSE ストリーミング・ターン割り込み）

> **前提仕様**: [000-ModuleAndDirectoryArchitecture.md](000-ModuleAndDirectoryArchitecture.md)（Part1・Part2 実装・検証済み、Part3 計画済み）

## 1. 背景 (Background)

`000-ModuleAndDirectoryArchitecture`（Part1〜Part3）により、以下の基盤が整備される。

- Part1（実装・検証済み）: ルートモジュール・依存境界テスト・Cursor Headless CLI アダプタ（`shared/libs/go/codingagent/cursor`）。
- Part2（実装・検証済み）: `features/agentd` バイナリ（`arctic-tern/server` 組み込み、SSE リバースプロキシ、ワークスペース単位のセッション破棄 `DELETE /api/v1/sessions/{id}?work_dir=...`）。
- Part3（計画済み）: `features/web` バイナリ（簡易認証、`//go:embed` SPA 配信、`/api/` の `agentd` 透過転送、ワークスペース指定・セッション一覧・破棄 UI）。

しかし、Part3 完了時点の Web UI は「ワークスペースの指定・セッション一覧表示・破棄」までであり、利用者がモバイル Web UI から実際にエージェントへ指示を送り、応答をリアルタイムに確認する対話機能が未実装である。

本仕様では、Part3 で構築した透過プロキシと認証基盤の上に、モバイル Web UI からの **セッション作成・メッセージ送信・SSE ストリーミング表示・ツール実行状況の表示・ターン割り込み・権限モード選択** を追加する。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-C1: 新規セッション作成**
  - 利用者は現在のワークスペースに対して、エージェント（既定: `cursor`）と権限モード（`read-only` / `workspace-write` / `danger-full-access`、既定: `read-only`）を指定して新規セッションを作成できること。
  - 作成直後にそのセッションの対話画面へ遷移し、セッション一覧にも反映されること。

- **REQ-C2: メッセージ送信と SSE ストリーミング表示**
  - 利用者は選択中のセッションに対してテキストメッセージを送信できること。
  - 送信後、`features/web` の透過プロキシ経由で `agentd` の SSE ストリームを受信し、アシスタントの応答テキスト（デルタ）を逐次画面に追記表示すること。
  - ストリーム完了時にターン完了状態へ遷移し、次のメッセージ入力が可能になること。

- **REQ-C3: ツール実行・エラーの可視化**
  - SSE ストリームに含まれるツール呼び出し（`tool_use`）およびツール結果（`tool_result`）を、応答本文と視覚的に区別できる折りたたみ可能なブロックとして表示すること。
  - エラーイベントまたはネットワーク切断が発生した場合、画面上にエラー内容を表示し、再試行または再接続できること。

- **REQ-C4: 実行中ターンの割り込み（キャンセル）**
  - エージェントがターンを実行中（ストリーミング中）のあいだ、送信ボタンの代わりに「停止（キャンセル）」操作を提供すること。
  - 停止を実行すると `agentd` のキャンセル API を呼び出し、実行中のターンを中断して待機状態へ戻すこと。

- **REQ-C5: 既存セッションの履歴表示と再開**
  - セッション一覧から既存セッションを選択したとき、過去の会話履歴を取得して表示すること。
  - 続けてメッセージを送信すると、同一セッションの続きとしてターンが実行されること（Cursor CLI の `--resume` 連携）。

- **REQ-C6: ワークスペース切替時のストリーム整理**
  - ストリーミング中にワークスペースを切り替えた場合、進行中の SSE 購読（`AbortController`）を即座に閉じ、切替前のセッション内容やストリーム断片が切替先の画面に混入しないこと。

### 2.2 任意要件 (Nice to Have)

- **REQ-CO1: 使用トークン量（Usage）の表示**
  - ターン完了イベントに含まれるトークン使用量をセッション画面のヘッダまたはフッタに控えめに表示する。
- **REQ-CO2: 画面リロード後の実行中ターン再接続フォロー**
  - 実行中セッションを開き直したとき、進行中の SSE ストリームに再接続して追従する。

### 2.3 制約事項・対象外

- **対象ワークスペースの登録機能**は引き続き対象外とする（`backlog:5ded9480-a52f-43b7-a0bf-aff566caa175`）。
- **Web Push 通知・Slack 連携**は後続仕様とする。
- **透過プロキシ方針の維持**: `features/web` の Go バックエンドに会話状態を持たせず、すべてのセッション・ターン API は `agentd` への透過プロキシ（`FlushInterval = -1`）経由で処理する。

---

## 3. 実現方針 (Implementation Approach)

### 3.1 通信フロー

```mermaid
sequenceDiagram
    participant U as 利用者 (Mobile SPA)
    participant W as features/web (認証 + SSE Proxy)
    participant A as features/agentd (CAWA + Cursor Adapter)

    U->>W: POST /api/v1/sessions (agent="cursor", work_dir, sandbox_mode)
    W->>A: 透過転送
    A-->>U: 201 Created (session_id)

    U->>W: POST /api/v1/sessions/{id}/messages (Accept: text/event-stream)
    W->>A: 透過転送 (FlushInterval = -1)
    loop ストリーミング
        A-->>U: SSE event (text delta / tool_use / tool_result)
    end
    A-->>U: SSE event (done / usage)

    opt 実行中に停止
        U->>W: POST /api/v1/sessions/{id}/cancel
        W->>A: 透過転送
        A-->>U: 200 OK
    end
```

### 3.2 主要コンポーネント

1. **フロントエンド (`features/web/web/src/`)**
   - `api/sessions.ts`: セッション作成、履歴取得、メッセージ送信（`fetch` + `ReadableStream` による SSE パース、`AbortController` 対応）、キャンセル API クライアント。
   - `components/ChatView.tsx`: 履歴表示、ストリーミング中の逐次レンダリング、ツール実行ブロックの折りたたみ表示、送信／停止フォーム。
   - `components/NewSessionForm.tsx`: 権限モード選択と新規セッション作成 UI。
   - `App.tsx`: ワークスペース切替時の `AbortController.abort()` と選択セッションのリセット。
2. **バックエンド (`features/web`)**
   - Part3 の透過リバースプロキシ（`FlushInterval = -1`）をそのまま利用する。SSE の長時間接続でタイムアウトしないよう、`http.Server.WriteTimeout` は設定しない（または `0` とする）。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **新規セッション作成とストリーミング対話**
   1. 認証済みの Web UI でワークスペース `ws-a` を指定し、権限モード `read-only` で新規セッションを作成する。
   2. メッセージを入力して送信する。
   3. 応答テキストのデルタが逐次表示され、ツール呼び出しブロックが折りたたまれた状態で表示され、完了後に再入力可能になる。
2. **既存セッションの履歴復元と継続送信**
   1. ページを再読み込み、または別セッションへ移動した後に先ほどのセッションを選択する。
   2. 過去のメッセージ履歴が表示される。
   3. 2 ターン目のメッセージを送信し、同一セッションで応答が返る。
3. **実行中ターンの割り込み**
   1. 応答に時間がかかるメッセージを送信し、ストリーミング中に「停止」ボタンを押す。
   2. キャンセル API が呼ばれ、ストリーミングが中断されて待機状態へ戻る。
4. **ワークスペース切替時のストリーム隔離**
   1. `ws-a` のセッションでストリーミング中に、ワークスペースを `ws-b` へ切り替える。
   2. `ws-a` の SSE 購読が中断され、`ws-b` の画面に `ws-a` のテキストやツール結果が混入しない。

---

## 5. テスト項目 (Testing for the Requirements)

### 5.1 要件と検証テストの対応表

| 要件 ID | 検証内容 | テスト種別 | 対象ファイル / 検証手段 |
| --- | --- | --- | --- |
| REQ-C1 | 権限モード指定での新規セッション作成と一覧反映 | フロントエンド単体テスト | `features/web/web/src/App.test.tsx` |
| REQ-C2 | メッセージ送信と SSE デルタの逐次表示・完了遷移 | フロントエンド単体テスト + 統合テスト | `features/web/web/src/components/ChatView.test.tsx`、`tests/integration/web/web_chat_test.go` |
| REQ-C3 | `tool_use` / `tool_result` 折りたたみ表示・エラー表示 | フロントエンド単体テスト | `features/web/web/src/components/ChatView.test.tsx` |
| REQ-C4 | 実行中の停止操作によるキャンセル API 呼び出しと状態復帰 | フロントエンド単体テスト + 統合テスト | `features/web/web/src/components/ChatView.test.tsx`、`tests/integration/web/web_chat_test.go` |
| REQ-C5 | 既存セッション選択時の履歴取得・2 ターン目送信 | フロントエンド単体テスト + 統合テスト | `features/web/web/src/App.test.tsx`、`tests/integration/web/web_chat_test.go` |
| REQ-C6 | ワークスペース切替時の `AbortController` 中断と表示分離 | フロントエンド単体テスト | `features/web/web/src/App.test.tsx` |

### 5.2 ビルド・全体検証

1. **全体ビルド＋単体テスト（Go ルート・フロントエンド・各 feature）**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **統合テスト（`web` 経由の対話・SSE ストリーミング・キャンセル）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebChat"
   ```

3. **統合テスト（`agentd` およびリポジトリ構造のリグレッション確認）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo,agentd"
   ```
