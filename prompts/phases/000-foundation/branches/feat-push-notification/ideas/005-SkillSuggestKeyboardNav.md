# 005: スキル候補のキーボード操作（↑↓ Enter）

> **前提仕様**: [001-ChatUXImprovements.md](001-ChatUXImprovements.md)（REQ-K1/K2 実装済み。任意 REQ-KO1 を本仕様で必須化）  
> **関連**: [002-ReloadTurnFollow.md](002-ReloadTurnFollow.md)（REQ-RO1 として先送りしていた同一事項）  
> **関連（独立）**: [004-UnifyToolHistoryAccordion.md](004-UnifyToolHistoryAccordion.md)（ツール履歴表示。本仕様の対象外）

## 0. 直前仕様の検証結果（verify-and-specify-next）

確かめた対象: `004-UnifyToolHistoryAccordion`（計画 `plans/004-UnifyToolHistoryAccordion.md`）。  
確かめた報告: なし（004 向け `_runs/procedures` は未作成。計画の総合判定と自分の再実行で判定）。

| 要件 | 判定 | 根拠（自分で実行／読んだもの） |
| --- | --- | --- |
| REQ-T1 外側 1・既定閉じ・`tool-history` | 満たしている | `ChatView.tsx` が単一 `<details data-testid="tool-history">`。単体で `open === false`・複数時も長さ 1 |
| REQ-T2 summary 件数・name/input/output・item | 満たしている | `ツール実行 (N件)`、`tool-history-item`、入出力文字列を Vitest で断言 |
| REQ-T3 ストリーム増加でも外側 1・入力保持 | 満たしている | `rerender` で tools 増加＋composer 下書き保持の単体 PASS |
| REQ-T4 履歴再表示・データモデル不変 | 満たしている | 表示のみ集約。`ToolBlock` / SSE 経路未変更。旧 `tool-block` 実装参照なし（非存在アサーションのみ） |
| REQ-TO1 / TO2 | 先送りのまま（任意） | 計画どおり未実装。問題ではない |

**ビルド／統合（再実行）**:

1. `./scripts/process/build.sh` → PASS（フロント Vitest 62、web/agentd 単体含む）
2. `./scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary"` → PASS（4）

**総合**: 004 必須は問題なし。直しの仕様は不要。次は 001/002 で繰り返し先送りだった **REQ-KO1（スキル候補のキーボード操作）** を実装対象にする。

---

## 1. 背景 (Background)

001 で行頭 `/` のスキルサジェスト（クリック選択）は入った。モバイルではタップで足りるが、物理キーボードや外付けキーボード、デスクトップ利用では **矢印で候補を選び Enter で確定**できないと、マウス／タップへ持ち替える摩擦がある。現状の `handleKeyDown` は Esc 閉じと Ctrl/Cmd+Enter 送信のみで、↑↓ Enter による候補操作は無い。

本仕様は、候補が表示されているあいだにキーボードだけで移動・確定できるようにする（001 の任意 REQ-KO1 / 002 の REQ-RO1 を必須化）。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-KBD1: 候補のハイライト移動（↑↓）**
  - スキル候補リスト（`data-testid="skill-suggest"`）が表示中かつ 1 件以上あるとき、コンポーザー上の **ArrowDown / ArrowUp** でハイライトを移動すること。
  - 既定のハイライトは **先頭（index 0）**。フィルタ文字列が変わって候補集合が変わったときは index を **0 にリセット**すること。
  - **端の挙動（仮）**: 先頭で ArrowUp、末尾で ArrowDown しても index は動かない（clamp。循環しない）。  
    — `backlog:c9b8df3f-0fb9-466b-9967-b34dc695c133`
  - ハイライト中の項目は見た目で分かること（例: `aria-selected="true"` または `data-active="true"` ＋ CSS）。テストからは `data-testid="skill-suggest-item"` のうち active な 1 件を特定できること。
  - Arrow キー処理時はブラウザ既定のキャレット移動を **preventDefault** すること（候補操作を優先）。

- **REQ-KBD2: Enter でハイライトを確定**
  - 候補表示中かつ 1 件以上あるとき、修飾なし **Enter**（IME 変換確定中 `isComposing` を除く）は、ハイライト中スキルを既存のクリック選択と同じ `applySkill` 経路で挿入し、候補を閉じること。
  - このときの Enter は **改行を挿入しない**・**メッセージを送信しない**。
  - **仮**: Ctrl/Cmd+Enter は従来どおり送信（候補より送信を優先してよい。送信時は候補を閉じる）。  
    — `backlog:5105c1db-cbb4-4b24-9bcd-73f3d611443e`
  - Esc は既存どおり候補を閉じるのみ（ハイライトや入力文字列は維持してよい）。

- **REQ-KBD3: 候補非表示時は既存キーバインドを壊さない**
  - 候補が閉じている、またはフィルタ結果 0 件でリストが出ていないときは、Enter＝改行、Ctrl/Cmd+Enter＝送信、の既存挙動を維持すること。
  - クリックによる候補選択（REQ-K1）は引き続き動作すること。

### 2.2 任意要件 (Nice to Have)

- **REQ-KBDO1: Home / End で先頭・末尾へジャンプ**
- **REQ-KBDO2: `aria-activedescendant` によるスクリーンリーダー連携の強化**

### 2.3 制約事項・対象外

- スキル一覧 API・列挙ロジック・挿入形式（`/<name>`）の変更は対象外（UI のキー操作のみ）。
- ツール履歴アコーディオン（004）、ナビ／ハンバーガー（003）、follow（002）は対象外。
- Tab キーでのフォーカス移動のカスタムは必須としない（ブラウザ既定でよい）。
- Playwright E2E 基盤の導入は対象外（Vitest で検証）。

---

## 3. 実現方針 (Implementation Approach)

### 3.1 状態と描画

```mermaid
stateDiagram-v2
  [*] --> Closed: 行頭が / でない
  Closed --> Open: 行頭 /
  Open --> Open: ↑↓ で index 変更
  Open --> Closed: Esc / 確定 / 行頭が / でなくなる
  Open --> Open: フィルタ変更で index=0
```

- 変更の中心は `features/web/web/src/components/ChatView.tsx` の `handleKeyDown` と候補リスト描画。
- 追加 state 例: `suggestIndex: number`（0 始まり）。`filteredSkills` が変わるたびに `0` へ。
- リスト項目に active 印を付与:

  ```tsx
  <button
    type="button"
    data-testid="skill-suggest-item"
    data-active={i === suggestIndex ? "true" : undefined}
    aria-selected={i === suggestIndex}
    className={i === suggestIndex ? "skill-suggest-item skill-suggest-item-active" : "skill-suggest-item"}
    onClick={() => applySkill(skill.name)}
  >
  ```

- `styles.css` に `.skill-suggest-item-active`（背景色の差など最小限）。

### 3.2 キー分岐（概念）

```tsx
function handleKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
  const listVisible = suggestOpen && !suggestSuppressed && filteredSkills.length > 0;

  if (e.key === "Escape" && suggestOpen) {
    e.preventDefault();
    setSuggestOpen(false);
    return;
  }

  if (listVisible && e.key === "ArrowDown") {
    e.preventDefault();
    setSuggestIndex((i) => Math.min(i + 1, filteredSkills.length - 1));
    return;
  }
  if (listVisible && e.key === "ArrowUp") {
    e.preventDefault();
    setSuggestIndex((i) => Math.max(i - 1, 0));
    return;
  }
  if (listVisible && e.key === "Enter" && !e.ctrlKey && !e.metaKey && !e.nativeEvent.isComposing) {
    e.preventDefault();
    applySkill(filteredSkills[suggestIndex].name);
    return;
  }

  // 既存: Ctrl/Cmd+Enter 送信
  if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && !e.nativeEvent.isComposing) {
    e.preventDefault();
    submitMessage();
  }
}
```

### 3.3 テスト

- `ChatView.test.tsx` にキーボードケースを追加（複数スキルを mock し、`/`` で全件表示）。

---

## 4. 検証シナリオ (Verification Scenarios)

1. 行頭 `/` で候補が複数出る。既定で先頭がハイライト。ArrowDown で次へ、ArrowUp で戻る。先頭／末尾でさらに押しても止まっている。
2. ハイライトを 2 件目にした状態で Enter → `/second-skill` が挿入され、候補が閉じる。メッセージは送信されない。
3. 候補表示中に Ctrl+Enter → メッセージが送信される（従来どおり）。
4. 候補を閉じた状態（または `/` 無し）で Enter → 改行のみ。送信されない。
5. Esc で候補が閉じ、その後の Enter は改行に戻る。
6. `/fo` のようにフィルタして候補集合が変わると、ハイライトは先頭に戻る。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-KBD1 | `ChatView.test.tsx`: 複数スキル mock → ArrowDown/Up で `data-active`（または `aria-selected`）が移動。端で clamp |
| REQ-KBD2 | 同上: Enter で `applySkill` 相当の入力置換、`onSend` 未呼び出し。Ctrl+Enter で `onSend` |
| REQ-KBD3 | 候補非表示時 Enter で改行維持・送信なし（既存ケースの回帰） |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. Web 統合テスト（スキル API・チャットリグレッション）:
   `scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary|Skills"`

3. （本仕様はフロントキー操作のため agentd / Push カテゴリは必須ではない）

---

## 6. 決定事項（仮）

- Enter（候補オープン時）= ハイライト確定 / Ctrl+Enter = 送信 — `backlog:5105c1db-cbb4-4b24-9bcd-73f3d611443e`
- 矢印の端 = clamp（wrap しない） — `backlog:c9b8df3f-0fb9-466b-9967-b34dc695c133`
