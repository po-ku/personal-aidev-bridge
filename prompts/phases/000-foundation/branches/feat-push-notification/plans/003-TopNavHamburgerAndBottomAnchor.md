# 003-TopNavHamburgerAndBottomAnchor

> **Source Specification**: [003-TopNavHamburgerAndBottomAnchor.md](../ideas/003-TopNavHamburgerAndBottomAnchor.md)

## Goal Description

ログイン後の Web SPA 上部で、(1) セッション周りの操作群（Push・WS・切替・新規・一覧）をハンバーガーメニューに畳み、(2) 「一番下へ」アンカーで composer（無ければ `page-bottom`）へ飛ぶ導線を追加し、チャット領域を主面にする。

## User Review Required

None.（仕様の仮決定は backlog 済み: 常時ハンバーガー / composer 優先着地）

## Requirement Traceability

> **Traceability Check**: 仕様の Must を本計画で実装する。Nice to Have は先送り。

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-N1: 「一番下へ」アンカー（`jump-bottom`、composer 優先 / `page-bottom` フォールバック） | Proposed Changes > `App.tsx`、`ChatView.tsx` |
| REQ-N2: セッション周りをハンバーガーに畳む（常時、`nav-menu-toggle` / `nav-menu`、Esc） | Proposed Changes > `App.tsx`、`styles.css` |
| REQ-N3: `ChatView` はメニュー外。開閉で入力・ストリームを破棄しない | Proposed Changes > `App.tsx`（構造分離） |
| REQ-N4: キーボード到達、`aria-expanded` / `aria-label` | Proposed Changes > `App.tsx` |
| REQ-NO1: 閉じたバーの要約表示 | 先送り（任意。本計画では実装しない） |
| REQ-NO2: スムーズスクロール | 先送り（任意。本計画では実装しない） |
| 制約: ログイン画面・002・context/usage は対象外 | 本計画の変更範囲外 |
| 検証シナリオ 1〜6 | Verification Plan + `App.test.tsx` / `ChatView.test.tsx` |

## Proposed Changes

依存関係順・テスト先行（TDD）。`_test` を各実装の直前に置く。Go / バックエンド変更は無し。

### 1. ChatView: composer アンカー ID

#### [MODIFY] `features/web/web/src/components/ChatView.test.tsx`
*   **Description**: 入力フォームに着地用 `id` があることを検証するケースを追加。
*   **ケース**:
    *   レンダー後、`document.getElementById("chat-composer")` が存在し、その配下（または同一要素）に `data-testid="chat-input"` があること。

#### [MODIFY] `features/web/web/src/components/ChatView.tsx`
*   **Description**: composer フォームにフラグメント着地用 ID を付与。
*   **Technical Design**:
    ```tsx
    <form id="chat-composer" onSubmit={handleSubmit}>
      <textarea data-testid="chat-input" /* 既存 props 維持 */ />
      {/* skill-suggest / send|cancel は既存どおり */}
    </form>
    ```
*   **Logic**:
    1. 既存の `<form onSubmit={handleSubmit}>` に `id="chat-composer"` を追加するだけ。
    2. Props・state・ストリーム表示は変更しない（REQ-N3: メニュー開閉と無関係）。

---

### 2. App: 上部バー・ハンバーガー・一番下へ

#### [MODIFY] `features/web/web/src/App.test.tsx`
*   **Description**: ナビ開閉・アンカー着地・既存ワークスペース／セッション操作の前提（メニューを開く）を追加。
*   **Technical Design（ヘルパ）**:
    ```typescript
    function openNavMenu() {
      const toggle = screen.getByTestId("nav-menu-toggle");
      if (toggle.getAttribute("aria-expanded") !== "true") {
        fireEvent.click(toggle);
      }
      expect(screen.getByTestId("nav-menu")).not.toHaveAttribute("hidden");
    }

    function closeNavMenu() {
      const toggle = screen.getByTestId("nav-menu-toggle");
      if (toggle.getAttribute("aria-expanded") === "true") {
        fireEvent.click(toggle);
      }
      expect(screen.getByTestId("nav-menu")).toHaveAttribute("hidden");
    }
    ```
*   **新規ケース（テーブル駆動に近い列挙）**:

    | ケース名 | 前提 | 操作 | 期待 |
    | --- | --- | --- | --- |
    | 初期はメニュー閉じ | ログイン後ビュー | なし | `nav-menu-toggle` の `aria-expanded="false"`、`nav-menu` に `hidden`。`jump-bottom` 文言「一番下へ」、`href="#page-bottom"`（セッション未選択） |
    | トグルで開閉 | 同上 | トグル click ×2 | 開: `aria-expanded="true"`・`hidden` 無し。閉: 逆。パネル内に「登録済みワークスペース」相当の操作（切替フォーム等） |
    | Esc で閉じる | メニュー開 | `Escape` keydown（window） | `aria-expanded="false"`、`nav-menu` が `hidden` |
    | composer ありの着地 | WS 切替→セッション選択 | `jump-bottom` の `href` | `href="#chat-composer"`。`#chat-composer` 要素が DOM にある |
    | composer 無しの着地 | セッション未選択 | `jump-bottom` | `href="#page-bottom"`。`#page-bottom` が `main` 末尾にある |
    | メニュー外にチャット | セッション選択済み・メニュー閉じ | なし | `chat-input` / `chat-messages` が取得できる |
    | 開閉で入力保持 | セッション選択・入力中 | メニュー開→閉 | `chat-input` の value が保持される |
    | 開閉でストリーム継続 | 送信中（streaming mock） | メニュー開→閉 | `chat-cancel` が残り、`streaming` 表示が消えない（停止ボタンが残る） |
    | 切替成功で自動閉じ（推奨） | メニュー開 | 絶対パスで切替成功 | メニューが閉じる（`aria-expanded="false"`） |
    | セッション選択で自動閉じ（推奨） | ready・メニュー開 | セッションボタン click | メニューが閉じる |

*   **既存ケースの改修**:
    *   `getByLabelText("ワークスペース")` / `切替` / `create-session-btn` / `ws-select-*` / `push-toggle-btn` / 追加・解除・破棄など **メニュー内操作** の前に `openNavMenu()` を呼ぶ。
    *   チャット操作（`chat-input` / `chat-send` / `chat-cancel` / `chat-messages`）はメニューを開かない（閉じたまま到達できること＝REQ-N3）。
    *   Launch params で自動オープンしたケースでも、チャット到達はメニュー外のまま。メニュー内の要素を触るときだけ `openNavMenu()`。

#### [MODIFY] `features/web/web/src/App.tsx`
*   **Description**: ログイン後 `main` を上部バー + 折りたたみメニュー + チャット領域 + フォールバックアンカーに再構成。
*   **Technical Design**:
    ```tsx
    // state（ログイン後ビューで使用）
    const [navOpen, setNavOpen] = useState(false);

    // Esc で閉じる
    useEffect(() => {
      if (!navOpen) return;
      function onKeyDown(e: KeyboardEvent) {
        if (e.key === "Escape") {
          setNavOpen(false);
        }
      }
      window.addEventListener("keydown", onKeyDown);
      return () => window.removeEventListener("keydown", onKeyDown);
    }, [navOpen]);

    // 着地先
    const jumpHref = selectedSession ? "#chat-composer" : "#page-bottom";

    // ログイン後 return の骨格:
    return (
      <main key="app-view">
        <header className="app-top-bar">
          <h1>personal-aidev-bridge</h1>
          <button
            type="button"
            data-testid="nav-menu-toggle"
            aria-expanded={navOpen}
            aria-controls="nav-menu"
            onClick={() => setNavOpen((o) => !o)}
          >
            メニュー
          </button>
          <a data-testid="jump-bottom" href={jumpHref}>
            一番下へ
          </a>
        </header>

        <div
          id="nav-menu"
          data-testid="nav-menu"
          role="region"
          aria-label="セッションメニュー"
          hidden={!navOpen}
        >
          {/* 既存: Push トグル section（pushEnabled 時） */}
          {/* 既存: 登録済みワークスペース section + 追加 form + wsError + launchError */}
          {/* 既存: ワークスペース切替 form */}
          {/* 既存: loading / error 表示 */}
          {/* 既存: ready 時 NewSessionForm + セッション一覧 ul */}
        </div>

        {selectedSession && state.kind === "ready" && (
          <ChatView /* 既存 props そのまま */ />
        )}

        <div id="page-bottom" />
      </main>
    );
    ```
*   **Logic**:
    1. `navOpen` 初期値は `false`（閉じ）。画面幅による分岐は作らない（常時ハンバーガー: backlog `f2eb9443-...`）。
    2. トグルは `type="button"`。`aria-expanded={navOpen}`。ラベル文言は「メニュー」でよい（可視テキストでキーボード到達可能）。
    3. パネルは常に DOM に置き `hidden={!navOpen}` で出し分け（閉じると見えない・主面はチャット）。`data-testid="nav-menu"`、`aria-label="セッションメニュー"`。
    4. 「一番下へ」は `<a data-testid="jump-bottom" href={jumpHref}>`。`selectedSession != null` のとき `#chat-composer`、それ以外 `#page-bottom`（backlog `befe8db8-...`）。ブラウザ標準フラグメント遷移。`scroll-behavior` は付けない（REQ-NO2 先送り）。
    5. `main` 末尾に常時 `<div id="page-bottom" />` を置く。
    6. `ChatView` は `nav-menu` の外に置く。メニュー開閉は `messages` / `streaming` / `ChatView` 内 `input` state を触らない。
    7. **自動閉じ（推奨・本計画で実装）**:
       *   `loadWorkspace` 成功で `setState({ kind: "ready", ... })` する経路、および相対パス拒否以外の切替成功時に `setNavOpen(false)`。
       *   `handleSelectSession`（および launch からの `openSessionChat` 成功）でも `setNavOpen(false)`。
       *   破棄・Push トグル・追加／解除では閉じなくてよい（メニュー内継続操作を想定）。
    8. 外側クリック閉じは実装しない（任意・必須外）。
    9. ログイン `main`（`state.kind === "login"`）は変更しない。

---

### 3. スタイル（上部バー）

#### [MODIFY] `features/web/web/src/styles.css`
*   **Description**: 上部バー横並びとタッチしやすい最小サイズ。メニューパネルの z-index をスキルサジェストと衝突しない範囲に。
*   **Technical Design**:
    ```css
    .app-top-bar {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.5rem 0.75rem;
    }

    .app-top-bar h1 {
      flex: 1 1 auto;
      margin: 0;
      font-size: 1.25rem;
    }

    .app-top-bar [data-testid="nav-menu-toggle"],
    .app-top-bar [data-testid="jump-bottom"] {
      min-height: 44px;
      min-width: 44px;
      padding: 0.5rem 0.75rem;
      font: inherit;
      display: inline-flex;
      align-items: center;
      box-sizing: border-box;
    }

    [data-testid="nav-menu"]:not([hidden]) {
      position: relative;
      z-index: 5; /* .skill-suggest より低く保ち、チャット上のサジェストを優先 */
      margin: 0.5rem 0 1rem;
      padding: 0.75rem;
      border: 1px solid #ccc;
    }
    ```
*   **Logic**: 001 の 44px 目安に合わせる。過度な装飾はしない。

---

## Step-by-Step Implementation Guide

1. [/] **Failed-first: ChatView composer id**
   *   `ChatView.test.tsx` に `#chat-composer` 存在アサーションを追加し失敗を確認 → `ChatView.tsx` の form に `id="chat-composer"` を付与してグリーン。

2. [ ] **Failed-first: App ナビ／アンカー単体**
   *   `App.test.tsx` にヘルパ `openNavMenu` / `closeNavMenu` と新規ケース（初期閉じ・トグル・Esc・href 切替・メニュー外チャット・入力保持）を追加し失敗を確認。

3. [ ] **App レイアウト実装**
   *   `App.tsx` に `navOpen`、Esc effect、上部バー、`nav-menu` への既存操作群の移動、`jump-bottom`、`page-bottom`、自動閉じを実装。

4. [ ] **既存 App テストの追随**
   *   メニュー内操作の前に `openNavMenu()` を挿入。チャット系は閉じたまま。全ケース・グリーンまで直す。

5. [ ] **スタイル**
   *   `styles.css` に `.app-top-bar` とメニューパネル規則を追加。

6. [ ] **ストリーム継続ケース**
   *   既存の streaming mock ケースを流用／拡張し、送信中にメニュー開閉しても `chat-cancel` が残ることを断言。

7. [ ] **Verification Plan を実行**（下記）。成功後に総合判定を記入。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   Vitest: `App.test.tsx` / `ChatView.test.tsx` の新規・改修ケースが全て PASS すること。

2. **Web Integration Tests**（SPA アセット／既存 API のリグレッション。本仕様の DOM 構造は単体で担保）:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary|Workspace|WebPush"
   ```
   *   **Log Verification**: `TestWebBinaryServesSPAAndProxies` 等が SPA 配信で失敗していないこと。チャット SSE / Push / Workspace CRUD が失敗していないこと。
   *   agentd カテゴリは本仕様で触らないため省略可。

3. **E2E (Playwright)**:
   *   **本計画では追加しない。** `tests/e2e/` は `.gitkeep` のみで Playwright 基盤が未導入のため。GUI 変更の自動検証は Vitest（`App` / `ChatView`）で代替する。理由: 先行計画 `000` / `001` / `002` と同様。

### テスト項目設計（ボトムアップ）

| Step | 対象 | 手段 | 確認内容 |
| --- | --- | --- | --- |
| 1 | `ChatView` composer `id` | 単体 | `#chat-composer` と `chat-input` の関係 |
| 2 | App ナビ開閉・Esc・href | 単体 | REQ-N1/N2/N4 の DOM・属性 |
| 3 | メニュー外 ChatView | 単体 | 閉じたまま入力・メッセージ到達（REQ-N3） |
| 4 | 開閉の非破壊 | 単体 | 入力保持・streaming 継続 |
| 5 | 既存 WS/セッション/Push/Launch | 単体（追随） | メニュー開いてから従来操作が通る |
| 6 | web 統合リグレッション | 統合 | バイナリ／チャット／WS／Push が壊れていない |

### テスト項目設計のセルフレビュー（testing-rules §8）

| # | 観点 | 本計画での扱い |
|---|------|----------------|
| 1 | 正常系 | 初期閉じ・開閉・「一番下へ」href・メニュー外チャット |
| 2 | 異常系・境界 | セッション無し → `#page-bottom`。相対パス切替失敗時は自動閉じしない（成功時のみ閉じる） |
| 3 | 外部連携 | 本仕様は DOM のみ。統合は既存 web 経路のリグレッション |
| 4 | データ一貫性 | 開閉後も messages / input value / streaming UI が一致 |
| 5 | 状態遷移 | `navOpen` false→true→false、Esc、切替／選択で自動閉じ |
| 6 | 設定・構成 | 常時ハンバーガー（幅分岐なし） |
| 7 | 副作用 | メニュー開閉が abort / messages clear を起こさないこと |

**セルフレビュー判定**:
1. **網羅性**: シナリオ 1〜6 が単体ケースに対応。言える。
2. **証拠の十分性**: `aria-expanded` / `hidden` / `href` / 入力 value / `chat-cancel` 残存を直接断言。
3. **迂回排除**: `data-testid` 固定（`nav-menu-toggle` / `nav-menu` / `jump-bottom`）で意図 UI を指す。
4. **依存関係**: ChatView id → App アンカー → 既存操作追随の順。

### 総合判定プロセス（testing-rules §9）

全自動テスト成功後、計画書または再現レポートに次を記入する:

```markdown
### 総合判定結果
**判定**: ✅ 動作確認完了 / ⚠️ 条件付き確認完了 / ❌ 追加確認必要

#### テスト結果サマリ
- build.sh: [PASS/FAIL]
- integration web (WebChat|WebBinary|Workspace|WebPush): [PASS/FAIL] (件数)

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅/⚠️/❌ | |
| 2 | 部分的なエラー | ✅/⚠️/❌ | |
| 3 | 迂回処理による偽成功 | ✅/⚠️/❌ | jump-bottom の href と着地 id の双方を確認したか |
| 4 | アダプタ・コンフィグ | ✅/⚠️/❌ | N/A（フロント DOM） |
| 5 | テスト間依存 | ✅/⚠️/❌ | App.test 単独で成功するか |
| 6 | カバレッジ妥当性 | ✅/⚠️/❌ | N1〜N4 に単体があるか |
| 7 | 外部システム状態 | ✅/⚠️/❌ | 統合はローカル fake agentd |
```

## Documentation

`prompts/specifications` 配下の横断仕様は無し。本ブランチの idea を正本とする。

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-push-notification/ideas/003-TopNavHamburgerAndBottomAnchor.md`
*   **更新内容**: 実装完了後、必要なら「実装済み」メモやテストコマンドの追随を追記（実装時）。計画時点では仕様変更なし。
