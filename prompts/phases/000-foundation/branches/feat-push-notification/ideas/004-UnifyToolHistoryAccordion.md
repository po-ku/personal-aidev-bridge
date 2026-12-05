# 004: ツール／コマンド履歴アコーディオンの一本化

> **前提仕様**: [feat-core/ideas/001-WebChatAndStreaming.md](../../feat-core/ideas/001-WebChatAndStreaming.md)（REQ-C3: ツール実行の折りたたみ表示）  
> **関連**: [001-ChatUXImprovements.md](001-ChatUXImprovements.md)（チャット本体 UX）  
> **関連（独立）**: [003-TopNavHamburgerAndBottomAnchor.md](003-TopNavHamburgerAndBottomAnchor.md)（ナビ構成。本仕様の描画対象外）

## 1. 背景 (Background)

Web チャットでは、アシスタント応答に含まれる各 `tool_use` / `tool_result` を、ツールごとに `<details data-testid="tool-block">` として並べている（feat-core REQ-C3）。エージェントが多数のツールやシェルコマンドを連続実行すると、折りたたまれていても **アコーディオンの見出しが縦に連なり**、応答本文や入力欄までの視線・スクロールが阻害される。

日常利用では「実行ログは必要だが、既定では一かたまりに隠したい」という摩擦がある。本仕様は、**同一アシスタントメッセージ内のツール／コマンド履歴を 1 つのアコーディオンにまとめ**、展開したときだけ詳細を見られるようにする。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-T1: メッセージ単位でツール履歴を 1 アコーディオンにする**
  - 1 件のアシスタントメッセージに `tools` が 1 件以上あるとき、ツール表示の外側は **単一** の折りたたみ要素とすること。
  - ツール件数が 2 以上でも、外側の `<details>`（または同等）は **1 つだけ**とする。0 件のときはツール用アコーディオンを出さない。
  - 既定は **閉じた状態**（`open` にしない）。
  - 外側要素に `data-testid="tool-history"` を付けること。
  - **対象範囲（仮）**: 当該メッセージの **すべての** `tool_use` / `tool_result`（シェル系に限定しない）。  
    — `backlog:a8933144-9ad3-4241-a15c-3ec23517ee67`

- **REQ-T2: 閉じたときの要約と、開いたときの内容**
  - 閉じた状態の見出し（`summary`）は、利用者が「ツール／コマンドの実行ログであること」と件数を分かること。例: `ツール実行 (3件)`（件数は当該メッセージの `tools.length`）。
  - 開いた状態では、各ツールについて少なくとも次を表示すること（順序は `tools` 配列順）。
    - ツール名（`name`）
    - 入力（`input`）があるときその内容
    - 出力（`output`）があるときその内容
  - 内側は **ネストした `<details>` を必須としない**。フラットな一覧（見出し + `pre` 等）でよい。個別ツール行に識別用 `data-testid="tool-history-item"` を付けてよい（推奨）。

- **REQ-T3: ストリーミング中も同じ構造を維持する**
  - ターン実行中にツールが追加されても、外側は常に 1 アコーディオンのまま件数・内容が更新されること。
  - 利用者が外側を開いたまま追加されても、入力中テキストや他メッセージを破棄しないこと（描画の差し替えのみ）。

- **REQ-T4: 既存の履歴再表示と互換**
  - セッション選択で載った履歴上のアシスタントメッセージでも、同じ 1 アコーディオン表示になること。
  - API・SSE のイベント形（`tool_use` / `tool_result`）や `ToolBlock` のデータモデルは変えないこと（表示の集約のみ）。

### 2.2 任意要件 (Nice to Have)

- **REQ-TO1: 内側もツール単位のネスト折りたたみ**
  - 外側 1 つの中に、ツールごとの小さな `<details>` を残してもよい（必須ではない。仮方針はフラット一覧）。
- **REQ-TO2: 実行中インジケータ**
  - ストリーミング中かつ当該ツールの `output` 未到着のとき、行に「実行中」等を出してもよい。

### 2.3 制約事項・対象外

- ツール呼び出しのフィルタリング、抑止、サーバ側の集約 API は対象外（クライアント表示のみ）。
- ナビ／ハンバーガー（003）、リロード後フォロー（002）、context 使用率の計算変更は対象外。
- 見た目の過度な装飾・新規デザインシステム導入は不要。既存 `styles.css` の延長で足りる範囲とする。

---

## 3. 実現方針 (Implementation Approach)

### 3.1 画面構成

```mermaid
flowchart TB
  Msg[アシスタントメッセージ]
  Body[本文]
  Acc["details#tool-history（1つ・既定閉じ）"]
  List[tools を順に一覧]
  Msg --> Body
  Msg --> Acc
  Acc -->|展開| List
```

- 変更の中心は `features/web/web/src/components/ChatView.tsx`。
- 現行:

  ```tsx
  {m.tools.map((tool) => (
    <details key={tool.id} data-testid="tool-block">...</details>
  ))}
  ```

- 変更後（概念）:

  ```tsx
  {m.tools && m.tools.length > 0 && (
    <details data-testid="tool-history">
      <summary>ツール実行 ({m.tools.length}件)</summary>
      <ul>
        {m.tools.map((tool) => (
          <li key={tool.id} data-testid="tool-history-item">
            <strong>{tool.name}</strong>
            {tool.input && <pre>{tool.input}</pre>}
            {tool.output && <pre>{tool.output}</pre>}
          </li>
        ))}
      </ul>
    </details>
  )}
  ```

- 互換: 既存テストの `tool-block` は `tool-history` / `tool-history-item` へ移行する。過渡的に外側へ `tool-block` を残す必要は無い（本仕様で testid を更新）。

### 3.2 データ

- `ToolBlock` / `ChatMessage.tools` / SSE パースは維持。
- 集約キーは「アシスタントメッセージ 1 件」。メッセージをまたいだ結合はしない。

### 3.3 スタイル

- 外側アコーディオンに軽い余白・枠があればよい。`.skill-suggest` の z-index と衝突しないこと。
- 内側 `pre` は既存ツール表示と同様に折り返し可能であること。

---

## 4. 検証シナリオ (Verification Scenarios)

1. ツール 1 件のアシスタント応答で、外側アコーディオンが 1 つだけ現れ、既定で閉じている。見出しに件数 `1` が含まれる。
2. ツール 3 件の応答で、外側の `<details>` は依然 1 つ。展開すると 3 件分の名前・入出力が見える。個別のトップレベルアコーディオンが 3 つ並ばない。
3. ストリーミング中に `tool_use` が増えても外側は 1 つのまま、件数表示が更新される。
4. セッションを選び直して履歴を表示しても、ツール付きメッセージは同じ 1 アコーディオン構造になる。
5. ツール 0 件のアシスタント応答では `tool-history` が出ない。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-T1 | フロント単体: `ChatView.test.tsx` で複数 tools 時 `getAllByTestId("tool-history")` が長さ 1、既定 `open === false` |
| REQ-T2 | 同上: summary に件数、展開（または DOM 内）で各 name / input / output。`tool-history-item` が tools 件数と一致 |
| REQ-T3 | `App.test.tsx` または `ChatView` に tools が増えるケースで外側が常に 1 |
| REQ-T4 | 既存の履歴ロード系単体がツール表示前提を新 testid に合わせて通ること |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. Web 統合テスト（チャット SSE リグレッション）:
   `scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary"`

3. （本仕様はフロント表示のため agentd / Push カテゴリは必須ではない）

---

## 6. 決定事項（仮）

- 対象: **全ツール**をメッセージ単位で 1 アコーディオン — `backlog:a8933144-9ad3-4241-a15c-3ec23517ee67`
- 内側: フラット一覧（ネスト details は任意 REQ-TO1）
- testid: 外側 `tool-history`、内側項目 `tool-history-item`（旧 `tool-block` は廃止）
