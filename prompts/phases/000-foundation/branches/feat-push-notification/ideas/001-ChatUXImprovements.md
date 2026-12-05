# 001: チャット UX 改善（コンテキスト使用率・長応答切断・スキル候補・送信ボタン）

> **前提仕様**: [feat-core/ideas/001-WebChatAndStreaming.md](../../feat-core/ideas/001-WebChatAndStreaming.md)（セッション作成・SSE・履歴・Usage 絶対値表示まで実装済み）

## 1. 背景 (Background)

モバイル Web UI の対話機能（`001-WebChatAndStreaming`）は一通り動くが、日常利用で次の摩擦がある。

1. **コンテキスト把握が弱い**: ターン完了時の `input_tokens` / `output_tokens` はヘッダに出るが、「あとどれくらいコンテキストを使えるか」が分からない。長い対話では応答末尾で使用率を見たい。
2. **長い応答で通信が切れる**: `WriteTimeout: 0` とプロキシ `FlushInterval: -1` は済んでいるが、長時間・長文のストリーム中に接続が落ちることがある。SPA 側の follow 再接続は旧 REQ-CO2 として先送りのまま。
3. **スキル起動の導線が無い**: ワークスペースには `.cursor/skills/*/SKILL.md` があるが、Web UI から一覧もサジェストもできない。行頭 `/` で候補を出したい。
4. **送信ボタンが小さい**: モバイル操作向けにタッチターゲットが不足している。

本仕様は上記 4 点をまとめて改善する。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-U1: 応答末尾のコンテキスト使用率表示**
  - ターン完了（SSE `result`）時、当該アシスタント応答の**末尾**にコンテキスト使用率を表示すること。
  - 表示形式の例: `context: 42% (84,000 / 200,000)`（パーセントは整数丸め可）。分子は `input_tokens`（`backlog:9a2aeae6-38e9-4f91-84f5-ab1f038890ca`）、分母は設定可能なコンテキスト上限。
  - ヘッダの絶対トークン表示は残してよいが、使用率の主表示は応答末尾とする。
  - 上限未設定・usage 欠落時は使用率を出さず、既存どおり安全に省略すること。

- **REQ-S1: ストリーム keep-alive**
  - 長時間の無音区間でも中間経路（ブラウザ・Tailscale・プロキシ）が idle 切断しにくいよう、SSE 経路で定期的な keep-alive（SSE comment、または既存 `progress` イベントのクライアント透過）を確保すること。
  - クライアントは keep-alive を本文に表示しないこと。

- **REQ-S2: 不意切断時の follow 再接続**
  - ストリーミング中にネットワーク切断やストリーム異常終了（利用者の明示キャンセル以外）が起きたとき、可能な範囲で `GET .../follow`（または同等の追従 API）へ再接続し、同一ターンの続きを表示すること（`backlog:0367bab5-0ffe-4d8c-8e5e-73228c91f178`）。
  - 再接続不能時は既存どおりエラーを表示し、履歴再取得で最新状態へ寄せられること。
  - 本仕様の必須範囲は「送信後ストリーム中の不意切断復旧」とする。画面リロード後の自動追従は任意（REQ-SO1）。

- **REQ-K1: 行頭 `/` のスキルサジェスト**
  - コンポーザーで**現在行の行頭**が `/` のとき、ワークスペース内スキル候補をポップアップ表示すること。
  - 候補はスキル名（ディレクトリ名）と短い説明（`SKILL.md` の description / 先頭見出し等）を含むこと。
  - `/` 以降の文字列で名前を前方一致フィルタすること。
  - 候補選択で、当該行の `/query` 部分を `/skill-name`（または利用規約に合わせた挿入形式）に置換すること。Esc / 行頭が `/` でなくなったら候補を閉じること。

- **REQ-K2: スキル一覧 API**
  - 認証済み利用者が、現在ワークスペースのスキル一覧を取得できる API を `features/web` に提供すること（例: `GET /api/web/skills?work_dir=...`）。
  - 列挙対象は当該 `work_dir` 配下の `.cursor/skills/*/SKILL.md`（存在しないディレクトリは空配列）。他ワークスペースやホスト全体のスキルは返さないこと。

- **REQ-B1: 送信ボタンの大型化**
  - `chat-send`（および対称のため `chat-cancel`）のタッチターゲットを拡大すること（目安: 最小高さ 44px 以上、十分な padding）。
  - モバイル幅でも押しやすいこと。見た目の過度な装飾は不要。

### 2.2 任意要件 (Nice to Have)

- **REQ-SO1: 画面リロード後の実行中ターン自動追従**
  - 旧 REQ-CO2。リロード後に実行中セッションを開いたとき follow で追従する。
- **REQ-KO1: スキル候補のキーボード操作**
  - ↑↓ で候補移動、Enter で確定。

### 2.3 制約事項・対象外

- 会話状態は引き続き `agentd` 側に置き、`features/web` は認証・SPA・補助 API（workspaces / push / skills）と透過プロキシに留める。
- スキルの**実行エンジン自体**は Cursor CLI / agentd に任せる。Web UI は候補提示とテキスト挿入のみ。
- コンテキスト上限の正確なモデルメタ取得は本仕様では必須としない（`backlog:9a2aeae6-38e9-4f91-84f5-ab1f038890ca`）。

---

## 3. 実現方針 (Implementation Approach)

### 3.1 コンテキスト使用率 (REQ-U1)

```mermaid
flowchart LR
  R[SSE result.usage] --> A[App: setUsage / message meta]
  C[context_window 設定] --> U[使用率 = input / window]
  A --> U
  U --> M[アシスタントメッセージ末尾に表示]
```

- `TokenUsage` に加え、フロントまたは web 設定から `context_window`（既定例: 200000）を参照。
- 使用率はターン完了時にそのアシスタントメッセージのメタとして保持し、`ChatView` で本文の下に `data-testid="chat-context-usage"` 等で描画。
- ヘッダの既存 `chat-usage` は互換のため維持可。

### 3.2 長応答の切断対策 (REQ-S1 / REQ-S2)

```mermaid
sequenceDiagram
  participant SPA
  participant Web as features/web
  participant Agentd as features/agentd

  SPA->>Web: POST .../messages (SSE)
  loop ストリーム
    Agentd-->>SPA: text / tool / progress
    Note over Web,Agentd: 無音時は keep-alive
  end
  alt 不意切断
    SPA->>Web: GET .../follow (再接続)
    Web->>Agentd: 透過
    Agentd-->>SPA: 続きの SSE
  end
```

1. **Keep-alive**: arctic-tern の tool heartbeat / progress を SPA が無視せず接続維持に使う。必要なら web プロキシで SSE comment（`: ping`）を定期 flush。クライアントパーサは comment / 未知イベントをスキップ。
2. **Follow 再接続**: `sessions.ts` に follow クライアントを追加。`App.tsx` で Abort 以外の切断時に再接続（回数上限・backoff）。キャンセルボタンによる中断では再接続しない。
3. **観測**: 切断時にフロント／サーバで理由（abort / network / EOF）をログし、再現しやすくする。

### 3.3 スキルサジェスト (REQ-K1 / REQ-K2)

1. **Backend**: `features/web/internal/...` に skills 列挙（`work_dir/.cursor/skills/*/SKILL.md` を読み、name + description）。`auth.Guard` 配下にルート追加。パスは `work_dir` 配下に正規化してディレクトリトラバーサルを防ぐ。
2. **Frontend**: `api/skills.ts` + `ChatView`（または専用 `SkillSuggest`）で行頭 `/` 検知。ワークスペース切替時に一覧を再取得（または初回 `/` 時に lazy fetch）。
3. **挿入形式**: 行の `/partial` を `/<skill-name>` に置換（説明文は挿入しない）。実際のスキル呼び出しはエージェント側の解釈に委ねる。

### 3.4 送信ボタン (REQ-B1)

- `styles.css` に `.chat-send` / `.chat-cancel`（または共通 `.chat-action`）を追加。`ChatView` のボタンに class を付与。
- 単体テストはクラス存在または計算スタイル／アクセシブルネームで回帰を固定。見た目のピクセル完璧さは必須としない。

### 3.5 主要変更箇所（想定）

| 領域 | パス |
|------|------|
| SPA チャット | `features/web/web/src/components/ChatView.tsx`, `App.tsx`, `styles.css` |
| SSE クライアント | `features/web/web/src/api/sessions.ts` |
| スキル API / UI | `features/web/internal/...`, `features/web/web/src/api/skills.ts` |
| 統合テスト | `tests/integration/web/` |
| 設定 | `settings/web.yaml`（context_window 等、必要なら） |

---

## 4. 検証シナリオ (Verification Scenarios)

1. **コンテキスト使用率**
   1. セッションでメッセージを送り、ターンを完了させる。
   2. アシスタント応答の末尾に使用率（% と分子/分母）が表示される。
   3. usage が無い場合は末尾使用率が欠けるが、エラーにならない。
2. **長応答切断の耐性**
   1. 長時間かかるターン（ツール実行を含む）を開始する。
   2. 無音区間があってもストリームが維持される、または不意切断後に follow で続きが復元される。
   3. 「停止」を押した場合は再接続せず待機状態に戻る。
3. **スキルサジェスト**
   1. コンポーザーで行頭に `/` を入れると候補が出る。
   2. `/sk` のように入力すると名前で絞り込まれる。
   3. 候補を選ぶと `/skill-name` が挿入され、候補が閉じる。
4. **送信ボタン**
   1. 送信（および停止）ボタンが従来より大きく押しやすい。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-U1 | フロント単体: `ChatView.test.tsx` / `App.test.tsx` で末尾使用率表示。`sessions` の usage 適用テストを更新 |
| REQ-S1 / REQ-S2 | フロント単体: keep-alive 無視・follow 再接続のモック。統合: `tests/integration/web` で長ストリームまたは切断シミュレート（可能な範囲） |
| REQ-K1 / REQ-K2 | Go 単体: skills 列挙と path 正規化。フロント単体: `/` サジェスト UI。統合: `GET /api/web/skills` |
| REQ-B1 | フロント単体: 送信ボタンに大型化用 class / testid が付くこと |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. Web 統合テスト（チャット・スキル API・既存 Web リグレッション）:
   `scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary|Skills|Workspace"`

3. agentd 透過・セッション系のリグレッション（follow / SSE に触れる場合）:
   `scripts/process/integration_test.sh --categories "agentd" --specify "Workspace|Session|Stream|Follow"`

---

## 6. 仮の決定・確認事項

- コンテキスト使用率の分母: `backlog:9a2aeae6-38e9-4f91-84f5-ab1f038890ca`
- 長応答切断の再接続範囲: `backlog:0367bab5-0ffe-4d8c-8e5e-73228c91f178`
