# 003-SessionListUX-SandboxDefault

> **Source Specification**: [002-SessionListUX-SandboxDefault.md](../ideas/002-SessionListUX-SandboxDefault.md)  
> **決着**: 通知オフは確認ダイアログ必須 — `backlog:60caeae4-65e1-422e-88e8-81bb0530f5a4`  
> **決着**: 一覧 API は `sandbox_mode` / `created_at` を返しうる。SPA は API 優先、欠落時は localStorage／`unknown` — `backlog:b732de27-5d66-45b9-a0d1-1ad057dde639`  
> **決着**: 非スタンドアロンではオフ非表示・オンはエラー — `backlog:ee2cd2dd-ba21-4da4-8ebf-e5e0b5525860`  
> **本計画対象外**: REQ-SO1／SO2、Playwright E2E 導入、Cursor `args.go`、agentd スキーマ拡張、Slack UI

## Goal Description

セッション一覧を「追番 + ID 先頭 4 文字 + 権限モード + status」表示にし、作成が古い順に並べる。新規セッションの権限モード既定を `workspace-write` にする。Web Push はスタンドアロン判定と購読状態を分離し、通常ブラウザではオン押下をエラー、スタンドアロン購読中のみオフ＋確認ダイアログ必須とする。

## User Review Required

None.（タブではオフ非表示・オンはエラーを現状案どおり決着 — `backlog:ee2cd2dd-ba21-4da4-8ebf-e5e0b5525860`）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-S1: 既定 `workspace-write` | `NewSessionForm.tsx` / `sessions.ts` + テスト |
| REQ-S2: ボタンに `sandbox_mode` | `formatSessionListLabel` + API 優先／localStorage フォールバック |
| REQ-S3: ID 先頭 4 文字 | `formatSessionListLabel`（API／内部 state はフル ID） |
| REQ-S4: 起動順追番 `1.`… | `sortSessionsForList` + ラベルの index |
| REQ-S5: standalone／購読分岐・オフ確認 | `isStandalone` / `syncPushSubscription` / `handlePushToggle` |
| REQ-SO1 / SO2 | **本計画では実装しない** |
| 検証シナリオ 1〜5 | Verification Plan（Vitest 主、web 統合回帰） |
| 制約: Playwright 非導入、CLI 非変更 | E2E 追加なし；Go バックエンド変更なし |

## Proposed Changes

依存関係順・**テスト先行（TDD）**。Vitest を各ロジック実装より先に書き、レッド→グリーン。`_test` / `*.test.ts(x)` を本番変更より先に記述する。

### 1. セッション一覧ラベル／並び（純関数）

#### [NEW] `features/web/web/src/sessionListLabel.test.ts`

*   **Description**: 追番・短縮 ID・権限モード・並びをテーブル駆動で固定する。
*   **ケース**:
    1. `formatSessionListLabel({ id: "a1b2cdef-xxxx", sandbox_mode: "workspace-write", status: "active" }, 1)`  
       → `"1. a1b2 (workspace-write / active)"`
    2. index `2`、`sandbox_mode` 欠落 → `"2. a1b2 (unknown / active)"`（status は入力どおり）
    3. ID が 4 文字未満 → 全文字を表示（例: `"ab"` → `"1. ab (...)"`）
    4. `sortSessionsForList`:
       - `created_at` が古い順（ISO 文字列昇順）
       - `created_at` 欠落／不正は **末尾**（または元相対順を安定維持）。同一時刻は入力順を維持（安定ソート）
       - 全件に `created_at` が無いときは **入力配列順のまま**

#### [NEW] `features/web/web/src/sessionListLabel.ts`

*   **Technical Design**:
    ```ts
    import type { SessionInfo } from "./api/client";

    export function shortSessionId(id: string): string {
      return id.slice(0, 4);
    }

    export function formatSessionListLabel(
      sess: Pick<SessionInfo, "id" | "status" | "sandbox_mode">,
      ordinal: number, // 1-based
    ): string {
      const mode = sess.sandbox_mode?.trim() || "unknown";
      return `${ordinal}. ${shortSessionId(sess.id)} (${mode} / ${sess.status})`;
    }

    export function sortSessionsForList(sessions: SessionInfo[]): SessionInfo[] {
      // stable sort by created_at ascending; missing/invalid -> +Infinity (after dated ones)
      // if no session has a parseable created_at, return [...sessions] unchanged order
    }
    ```
*   **Logic**:
    1. 表示例は仕様どおり `2. a1b2 (workspace-write / active)`。`agent_name` / `work_dir` はボタン可視ラベルから外す（破棄 aria はフル ID 維持）。
    2. 追番はソート後配列の `index + 1`。
    3. `created_at` パースは `Date.parse`。`NaN` は欠落と同等。

---

### 2. sandbox_mode フォールバック（SPA 保持）

#### [NEW] `features/web/web/src/sandboxModeStore.test.ts`

*   **ケース**:
    1. `rememberSandboxMode(id, "read-only")` → `lookupSandboxMode(id) === "read-only"`
    2. `forgetSandboxMode(id)` 後は `undefined`
    3. `localStorage` キー（仮）`pab.web.sandboxModes` に JSON マップとして永続化し、モジュール再読込相当で復元できる
    4. 不正 JSON でも throw せず空マップ

#### [NEW] `features/web/web/src/sandboxModeStore.ts`

*   **Technical Design**:
    ```ts
    const STORAGE_KEY = "pab.web.sandboxModes";

    export function rememberSandboxMode(sessionId: string, mode: string): void { ... }
    export function forgetSandboxMode(sessionId: string): void { ... }
    export function lookupSandboxMode(sessionId: string): string | undefined { ... }

    export function resolveSandboxMode(sess: SessionInfo): string {
      const fromApi = sess.sandbox_mode?.trim();
      if (fromApi) return fromApi;
      return lookupSandboxMode(sess.id) ?? "unknown";
    }
    ```
*   **Logic**:
    1. `handleCreateSession` 成功後に `rememberSandboxMode(created.id, sandboxMode)`。
    2. `handleDiscard` 成功後に `forgetSandboxMode(id)`。
    3. 一覧描画前に各 session へ `sandbox_mode: resolveSandboxMode(s)` をマージしたビュー用オブジェクトを渡す（state の生データは壊さない／または map 時のみ解決）。

---

### 3. 権限モード既定（REQ-S1）

#### [MODIFY] `features/web/web/src/api/sessions.test.ts`

*   **追加ケース**: `createSession("/ws-a")`（params 省略）の body が `sandbox_mode: "workspace-write"`。
*   既存の明示 `workspace-write` ケースは維持。`read-only` 明示ケースを 1 つ追加して回帰。

#### [MODIFY] `features/web/web/src/api/sessions.ts`

*   **Logic**: `const sandboxMode = params?.sandboxMode ?? "workspace-write";`

#### [MODIFY] `features/web/web/src/components/NewSessionForm.tsx`

*   **Logic**: `useState<SandboxMode>("workspace-write")`

#### [NEW] `features/web/web/src/components/NewSessionForm.test.tsx`（任意だが推奨）

*   **ケース**: マウント直後 `sandbox-mode-select` の value が `workspace-write`。変更せず submit → `onCreate` が `"workspace-write"` で呼ばれる。

---

### 4. App セッション一覧 UI

#### [MODIFY] `features/web/web/src/App.test.tsx`

*   **Description**: 一覧ラベル・既定作成・既存セレクタ更新。
*   **変更／追加**:
    1. モック `listSessions` が返すセッションに `sandbox_mode` / `created_at` を付与。
    2. 選択ボタン照合を  
       `getByRole("button", { name: /^1\. S1 \(workspace-write \/ active\)$/ })` のように新ラベルへ更新（現行 `/^S1 \(/` は壊れる）。
    3. 2 件・`created_at` 逆順で API が返しても画面は古い順で `1.` / `2.`。
    4. 新規セッション: select を触らず作成 → `createSession` が `{ sandboxMode: "workspace-write" }`（または等価）で呼ばれる。
    5. 破棄 aria は引き続き `破棄 ${fullId}`。

#### [MODIFY] `features/web/web/src/App.tsx`

*   **Logic（一覧）**:
    ```tsx
    {sortSessionsForList(state.sessions).map((s, i) => {
      const view = { ...s, sandbox_mode: resolveSandboxMode(s) };
      return (
        <li key={s.id}>
          <button type="button" onClick={() => void handleSelectSession(s)}>
            {formatSessionListLabel(view, i + 1)}
          </button>
          <button
            type="button"
            aria-label={`破棄 ${s.id}`}
            onClick={() => void handleDiscard(s.id, state.workDir)}
          >
            破棄
          </button>
        </li>
      );
    })}
    ```
    *   `handleSelectSession` / API 呼び出しはフル ID の `s` のまま。
    *   `handleCreateSession` / `handleDiscard` で sandboxModeStore を更新。

---

### 5. Push オン／オフ導線（REQ-S5）

#### [NEW] `features/web/web/src/pushEnv.test.ts`（または `api/push` 近く）

*   **ケース**:
    1. `matchMedia("(display-mode: standalone)").matches === true` → `isStandalone() === true`
    2. iOS: `(navigator as { standalone?: boolean }).standalone === true` → true
    3. 両方 false → false

#### [NEW] `features/web/web/src/pushEnv.ts`

*   **Technical Design**:
    ```ts
    export function isStandalone(): boolean {
      if (typeof window === "undefined") return false;
      if (window.matchMedia?.("(display-mode: standalone)")?.matches) return true;
      const nav = window.navigator as Navigator & { standalone?: boolean };
      return nav.standalone === true;
    }

    export async function hasPushSubscription(): Promise<boolean> {
      if (!("serviceWorker" in navigator)) return false;
      const reg = await navigator.serviceWorker.getRegistration();
      if (!reg?.pushManager) return false;
      return (await reg.pushManager.getSubscription()) != null;
    }
    ```

#### [MODIFY] `features/web/web/src/App.test.tsx`（Push 節）

*   **追加／更新**:
    1. 起動時: `hasPushSubscription`（または SW mock）が true なら初期ラベル「通知をオフ」（standalone mock 時）。
    2. **非スタンドアロン**: トグルは「通知をオン」。クリック → `enableBrowserPush` **未呼び出し**、`role="alert"` にホーム画面アプリ案内（文言は実装で固定しテストで部分一致）。購読状態は false のまま。
    3. **スタンドアロン + 購読中**: 「通知をオフ」表示。クリックで `window.confirm` を mock。
       - `confirm` → false: `disableBrowserPush` 未呼出、ラベルはオフのまま。
       - `confirm` → true かつ disable 成功: 「通知をオン」。
       - disable 失敗: エラー表示、ラベルはオフのまま。
    4. 既存の単純トグル成功ケースは standalone mock 前提に直す。

#### [MODIFY] `features/web/web/src/App.tsx`

*   **Logic**:
    1. VAPID 有効化の既存 effect に加え、`pushEnabled` 時に `void hasPushSubscription().then(setPushSubscribed)` で起動同期（非 standalone でも購読フラグは持てるが、**UI は常にオン表示**にする）。
    2. ボタンラベル:
       ```ts
       const pushLabel =
         isStandalone() && pushSubscribed ? "通知をオフ" : "通知をオン";
       ```
    3. `handlePushToggle`:
       ```ts
       async function handlePushToggle() {
         setPushError(null);
         if (!isStandalone()) {
           // Always treat as "on" attempt in browser tab.
           setPushError("ホーム画面のアプリから開いて通知をオンにしてください");
           return;
         }
         setPushBusy(true);
         try {
           if (pushSubscribed) {
             if (!window.confirm("通知をオフにしますか？")) {
               return;
             }
             await disableBrowserPush();
             setPushSubscribed(false);
           } else {
             await enableBrowserPush(pushPublicKey);
             setPushSubscribed(true);
           }
         } catch (err) {
           setPushError(err instanceof Error ? err.message : "Push 設定に失敗しました");
           // do not flip pushSubscribed on failure
         } finally {
           setPushBusy(false);
         }
       }
       ```
    4. 確認キャンセル時は `setPushBusy(false)` を確実に（`try/finally` または early return 前に busy 解除）。busy を立てるのは confirm 後でもよい（キャンセルで busy を汚さないなら confirm を先に呼ぶ）。

*   **推奨順序（busy 汚染防止）**:
    ```ts
    if (pushSubscribed) {
      if (!window.confirm("通知をオフにしますか？")) return;
      setPushBusy(true);
      try { await disableBrowserPush(); setPushSubscribed(false); }
      catch ...
      finally { setPushBusy(false); }
      return;
    }
    setPushBusy(true);
    try { await enableBrowserPush(...); ... } finally ...
    ```

---

## Step-by-Step Implementation Guide

1. **ラベル／ソート（レッド→グリーン）**:
   *   `sessionListLabel.test.ts` を追加し失敗を確認 → `sessionListLabel.ts` を実装。
2. **sandboxModeStore（レッド→グリーン）**:
   *   テスト追加 → `sandboxModeStore.ts` 実装。
3. **REQ-S1（レッド→グリーン）**:
   *   `sessions.test.ts` / `NewSessionForm` テスト更新 → `sessions.ts` / `NewSessionForm.tsx` の既定を `workspace-write`。
4. **App 一覧（レッド→グリーン）**:
   *   `App.test.tsx` のセレクタと追番ケースを先に直し失敗確認 → `App.tsx` 一覧を `sortSessionsForList` + `formatSessionListLabel` + `resolveSandboxMode` に切替。create/discard で store 更新。
5. **pushEnv（レッド→グリーン）**:
   *   `isStandalone` / `hasPushSubscription` テスト → 実装。
6. **Push UI（レッド→グリーン）**:
   *   `App.test.tsx` に非 standalone エラー、confirm キャンセル／確定／失敗を追加 → `handlePushToggle` とラベル分岐・起動同期を実装。
7. **最終 Verification Plan** を実行する。
8. **総合判定（testing-rules §9）** を本計画書に記録する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   **Log Verification**: Vitest で sessionListLabel / sandboxModeStore / sessions 既定 / NewSessionForm / App 一覧ラベル / Push 分岐が PASS。

2. **Integration Tests（Web 回帰）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebPush"
   ```
   *   **Log Verification**: 既存チャット／Push サーバ経路の回帰 PASS（本変更は SPA 中心のためサーバ契約は不変）。

3. **E2E Tests**:
   *   **本計画では追加しない。** 理由: 仕様が Playwright E2E 基盤導入を対象外とし、GUI の主証拠を Vitest と定めているため。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序
1. `shortSessionId` / `formatSessionListLabel` / `sortSessionsForList`
2. `sandboxModeStore` / `resolveSandboxMode`
3. `createSession` / `NewSessionForm` 既定
4. `isStandalone` / `hasPushSubscription`
5. `App` 一覧 DOM + Push 分岐（confirm／非 standalone）

#### 観点チェックリスト
| # | 観点 | 本計画 |
|---|------|--------|
| 1 | 正常系 | 既定 workspace-write、追番ラベル、standalone オフ確定 |
| 2 | 異常系 | 非 standalone オンエラー、confirm キャンセル、disable 失敗で購読維持 |
| 3 | 外部連携 | Push は既存 `enable`/`disable` mock；一覧は listSessions mock |
| 4 | データ | created_at ソート、localStorage 永続 |
| 5 | 状態 | 破棄で store 削除、起動時購読同期 |
| 6 | 設定 | VAPID 無効時トグル非表示（既存回帰） |
| 7 | 副作用 | API／内部はフル ID；CLI 非変更 |

#### セルフレビュー結果（§8.4）
1. 網羅性: REQ-S1〜S5 と検証シナリオ 1〜5 を Vitest でカバー。
2. 証拠の十分性: ラベルは role name の完全一致／正規表現、Push は mock 呼出有無と alert 文言。
3. 迂回排除: 純関数だけでなく App DOM 経路を通す。
4. 依存: 純関数 → store → form/api → App。

### 総合判定プロセス（testing-rules §9）

実装完了後、Verification Plan 全コマンド結果を踏まえ本節に総合判定結果を追記する。

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- `./scripts/process/build.sh` PASS（Vitest 87）
- `WebChat|WebPush` 統合 PASS

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップ | ✅ | なし |
| 2 | 部分エラー | ✅ | act 警告のみ（既存） |
| 3 | 迂回 | ✅ | App DOM + 純関数の両方 |
| 4 | コンフィグ誤適用 | ✅ | Push は standalone mock で分岐固定 |
| 5 | 順序依存 | ✅ | specify 単独 PASS |
| 6 | カバレッジ | ✅ | REQ-S1〜S5 |
| 7 | 外部状態 | ✅ | mock のみ |

#### 判定理由
追番ラベル・既定 workspace-write・Push 確認ダイアログ／非standalone エラーを Vitest で固定し、web 統合回帰も通過した。

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/main/ideas/002-SessionListUX-SandboxDefault.md`
*   **更新内容**: §6 の sandbox_mode API 仮決定を決着に合わせて「決定」へ更新（実装時または本計画コミット時）。

#### README
*   **必須更新なし**（仕様どおり REQ-S5 の README 追記は必須ではない）。
