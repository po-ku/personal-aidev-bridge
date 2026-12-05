# 004-UnifyToolHistoryAccordion

> **Source Specification**: [004-UnifyToolHistoryAccordion.md](../ideas/004-UnifyToolHistoryAccordion.md)

## Goal Description

アシスタントメッセージ内のツール実行表示を、ツールごとの複数 `<details data-testid="tool-block">` から、メッセージ単位の単一アコーディオン（`tool-history`）＋フラット一覧（`tool-history-item`）へ集約する。SSE / `ToolBlock` のデータ形は変えない。

## User Review Required

None.（対象範囲「全ツール」は仮決定済み: `backlog:a8933144-9ad3-4241-a15c-3ec23517ee67`）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-T1: メッセージ単位で外側 1 アコーディオン、既定閉じ、`tool-history` | Proposed Changes > `ChatView.tsx` / `ChatView.test.tsx` |
| REQ-T2: summary に件数、展開後 name/input/output、`tool-history-item` | Proposed Changes > `ChatView.tsx` / `ChatView.test.tsx` |
| REQ-T3: ストリーム中も外側は常に 1、入力破棄なし | Proposed Changes > `ChatView.test.tsx`（rerender で tools 増加） |
| REQ-T4: 履歴再表示も同じ構造、データモデル不変 | Proposed Changes（表示のみ。`sessions.ts` / App の SSE 適用は変更しない） |
| REQ-TO1 / REQ-TO2 | 先送り（任意。本計画では実装しない） |
| 制約: サーバ集約・003・002・context 計算は対象外 | 本計画の変更範囲外 |
| 検証シナリオ 1〜5 | Verification Plan + 単体 |

## Proposed Changes

依存関係順・テスト先行（TDD）。Go / API 変更は無し。

### 1. ChatView: ツール履歴の一本化

既存データ型（変更しない。計画に再掲）:

```typescript
export type ToolBlock = {
  id: string;
  name: string;
  input?: string;
  output?: string;
  isError?: boolean;
};

export type ChatMessage = {
  id: string;
  role: "user" | "assistant";
  content: string;
  tools?: ToolBlock[];
  contextUsage?: { percent: number; used: number; window: number };
};
```

#### [MODIFY] `features/web/web/src/components/ChatView.test.tsx`
*   **Description**: 旧 `tool-block` 前提を新 testid に置換し、複数ツール・0 件・ストリーム増加のケースを追加。
*   **Logic / ケース**:

    1. **既存ケース改修**（`renders messages, collapsible tool blocks, ...`）:
       *   `getByTestId("tool-block")` を廃止。
       *   `const hist = screen.getByTestId("tool-history") as HTMLDetailsElement`
       *   `expect(hist.open).toBe(false)`
       *   `expect(hist).toHaveTextContent(/ツール実行 \(1件\)/)`（summary 経由で件数が見えること）
       *   `expect(screen.getAllByTestId("tool-history-item")).toHaveLength(1)`
       *   `expect(screen.getByText("read_file")).toBeInTheDocument()`（または item 内の name）
       *   input / output 文字列（`a.go` / `package main`）が DOM にあること。

    2. **NEW: 複数ツールは外側 1 つ**:
       ```typescript
       tools: [
         { id: "t1", name: "read_file", input: '{"path":"a.go"}', output: "ok" },
         { id: "t2", name: "shell", input: '{"command":"ls"}', output: "a.go" },
         { id: "t3", name: "write", input: '{"path":"b.go"}' },
       ]
       ```
       *   `expect(screen.getAllByTestId("tool-history")).toHaveLength(1)`
       *   `expect(screen.queryByTestId("tool-block")).not.toBeInTheDocument()`
       *   `expect(screen.getAllByTestId("tool-history-item")).toHaveLength(3)`
       *   summary に `(3件)`。
       *   各 name と、ある input/output が見えること。

    3. **NEW: tools 無しでは非表示**:
       *   assistant に `tools` 無し（または `[]`）→ `queryByTestId("tool-history")` が null。

    4. **NEW: tools 増加でも外側は 1（REQ-T3）**:
       *   初期 `tools: [{ id: "t1", name: "read_file" }]` で render。
       *   `rerender` で同一メッセージの `tools` を 2 件に増やす。
       *   常に `getAllByTestId("tool-history")` 長さ 1、item 数 2、summary `(2件)`。
       *   同時に composer に入力した value（`fireEvent.change` 後）が rerender 後も保持されること（ChatView の local `input` state が tools props 更新で消えない）。

#### [MODIFY] `features/web/web/src/components/ChatView.tsx`
*   **Description**: ツールごとの `<details data-testid="tool-block">` を、単一 `tool-history` ＋ フラット一覧に置換。
*   **Technical Design**（仕様のコードを具体化）:
    ```tsx
    {m.tools && m.tools.length > 0 && (
      <details data-testid="tool-history" className="tool-history">
        <summary>ツール実行 ({m.tools.length}件)</summary>
        <ul className="tool-history-list">
          {m.tools.map((tool) => (
            <li key={tool.id} data-testid="tool-history-item" className="tool-history-item">
              <strong>{tool.name}</strong>
              {tool.input && <pre>{tool.input}</pre>}
              {tool.output && <pre>{tool.output}</pre>}
            </li>
          ))}
        </ul>
      </details>
    )}
    ```
*   **Logic**:
    1. `m.tools` が欠落または `length === 0` のとき、ツール UI を出さない。
    2. 外側 `<details>` に `open` 属性を付けない（既定閉じ）。
    3. 全 `ToolBlock` を配列順で 1 アコーディオンに含める（シェル限定分岐なし）。
    4. 内側にネスト `<details>` は置かない（REQ-TO1 先送り）。
    5. `isError` の特別表示は本計画では追加しない（既存どおり未使用なら無視）。
    6. Props・SSE 適用ロジック・`App.tsx` は変更しない。

#### [MODIFY] `features/web/web/src/styles.css`
*   **Description**: 外側アコーディオンと内側一覧の軽い余白。`.skill-suggest` より低い z-index を維持。
*   **Technical Design**:
    ```css
    .tool-history {
      margin: 0.5rem 0;
      border: 1px solid #ccc;
      padding: 0.25rem 0.5rem;
    }

    .tool-history-list {
      list-style: none;
      margin: 0.5rem 0 0;
      padding: 0;
    }

    .tool-history-item {
      margin: 0 0 0.75rem;
    }

    .tool-history-item pre {
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      margin: 0.25rem 0 0;
    }
    ```

## Step-by-Step Implementation Guide

1. [x] **Failed-first: ChatView テスト改修・追加**
   *   `ChatView.test.tsx` の既存 `tool-block` アサーションを新 testid 向けに書き換え、複数ツール／0 件／rerender 増加ケースを追加してレッドを確認。

2. [x] **ChatView 描画実装**
   *   `ChatView.tsx` の tools マップを上記単一 `<details data-testid="tool-history">` 構造に置換してグリーン。

3. [x] **スタイル**
   *   `styles.css` に `.tool-history` / `.tool-history-list` / `.tool-history-item` を追加。

4. [x] **リグレッション確認**
   *   `tool-block` 参照がリポジトリに残っていないこと（`features/web/web` 配下 grep）。
   *   Verification Plan を実行し、総合判定を記入。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   Vitest: `ChatView.test.tsx` の新規・改修ケースが全て PASS。

2. **Web Integration Tests**（表示変更のリグレッション。DOM 詳細は単体で担保）:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary"
   ```
   *   **Log Verification**: `TestWebChatStreamAndResume` / SPA 配信が失敗していないこと。
   *   本仕様は FS/DB/CLI を触らない純フロント表示のため、追加の Go 統合ケースは不要（理由: planning-rules §2.1 統合テスト必要性の例外に該当）。

3. **E2E (Playwright)**:
   *   **本計画では追加しない。** `tests/e2e/` は Playwright 基盤未導入のため。GUI 検証は Vitest（`ChatView`）で代替。理由: 先行計画 `000`〜`003` と同様。

### テスト項目設計（ボトムアップ）

| Step | 対象 | 手段 | 確認内容 |
| --- | --- | --- | --- |
| 1 | 単一ツールの外側 1・閉じ・件数 | ChatView 単体 | REQ-T1/T2 |
| 2 | 複数ツールでも外側 1・item 3 | ChatView 単体 | REQ-T1/T2 |
| 3 | tools 無しで非表示 | ChatView 単体 | 境界 |
| 4 | tools 増加 + 入力保持 | ChatView 単体 rerender | REQ-T3 |
| 5 | web chat 統合リグレッション | 統合 | REQ-T4（データ経路不変の間接確認） |

### テスト項目設計のセルフレビュー（testing-rules §8）

| # | 観点 | 本計画での扱い |
|---|------|----------------|
| 1 | 正常系 | 1 件・3 件・summary 件数・item 内容 |
| 2 | 異常系・境界 | tools 無し／空配列で非表示 |
| 3 | 外部連携 | 変更なし。統合は既存 SSE 経路リグレッション |
| 4 | データ一貫性 | ToolBlock フィールドが UI に出ること |
| 5 | 状態遷移 | tools 配列増加で件数・item 更新、外側は 1 のまま |
| 6 | 設定・構成 | シェル限定分岐なし（全ツール） |
| 7 | 副作用 | composer 入力が tools 更新で消えない |

**セルフレビュー判定**:
1. **網羅性**: シナリオ 1〜5 が単体に対応。言える。
2. **証拠の十分性**: `tool-history` 個数・`open`・件数文言・item 数・入出力文字列を直接断言。
3. **迂回排除**: 旧 `tool-block` が無いことを断言。
4. **依存関係**: ChatView 表示 → 統合リグレッションの順。データ層未変更。

### 総合判定プロセス（testing-rules §9）

### 総合判定結果
**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- build.sh: PASS
- integration web (WebChat|WebBinary): PASS (4)

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | なし |
| 2 | 部分的なエラー | ✅ | ログに異常なし |
| 3 | 迂回処理による偽成功 | ✅ | 実装・テストで `tool-block` は非存在アサーションのみ |
| 4 | アダプタ・コンフィグ | ✅ | N/A（表示のみ） |
| 5 | テスト間依存 | ✅ | ChatView.test は build.sh 内で成功 |
| 6 | カバレッジ妥当性 | ✅ | T1〜T4 を単体でカバー |
| 7 | 外部システム状態 | ✅ | 統合は fake agentd |

## Documentation

`prompts/specifications` 配下の横断仕様は無し。

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-push-notification/ideas/004-UnifyToolHistoryAccordion.md`
*   **更新内容**: 実装完了後、必要なら実装済みメモを追記（実装時）。計画時点では仕様変更なし。
