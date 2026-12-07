# 002: セッション一覧 UX と権限モード既定の変更

> **関連**: [001-WebChatAndStreaming.md](../../feat-core/ideas/001-WebChatAndStreaming.md)（セッション作成・権限モード）、[003-PWAAndWebPushNotifications.md](../../feat-core/ideas/003-PWAAndWebPushNotifications.md) / [005-DeviceWebPushSetup.md](../../feat-push-notification/ideas/005-DeviceWebPushSetup.md)（通知トグル）  
> **現状コード**: `features/web/web/src/components/NewSessionForm.tsx`（既定 `read-only`）、`features/web/web/src/api/sessions.ts`（`createSession` 既定 `read-only`）、`features/web/web/src/App.tsx`（一覧ボタンがフル ID、Push トグルはハンバーガー内）

## 1. 背景 (Background)

モバイル Web UI のセッション操作で、次の使い勝手の問題がある。

1. **権限モードの既定が `read-only`** のため、毎回 `workspace-write` に切り替えないと編集できるエージェントにならない（日常利用の主経路とズレる）。
2. **セッション選択ボタン**に権限モードが出ないため、どのセッションがどの権限か判別できない。
3. **セッション ID が長く**、一覧で識別しづらい。短いプレフィックスだけで足りる。
4. **起動（作成）順が分からない**ため、複数セッション時にどれが新しい／古いかが追いにくい。先頭に追番が欲しい。
5. **通知オフは「ボタンを押したあとの動作／確定までの導線」が弱い**うえ、**通常ブラウザタブとホーム画面追加アプリ（PWA／スタンドアロン）で出すべき操作が違う**。望ましい姿は次のとおり。
   - **当該アプリ（スタンドアロン）から開いているときだけ**「通知をオフ」が出る（購読中）。
   - **通常ブラウザ**では「通知をオン」が出るが、**実際にはオンにできずエラー**になる。
   - （発見性の問題ではない。）

本仕様は SPA 中心の UX／既定値変更とする。Cursor アダプタのフラグマッピング（`workspace-write` → CLI 既定権限）は既存のまま変えない。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-S1: 新規セッションの権限モード既定を `workspace-write` にする**
  - `NewSessionForm` の `<select>` 初期値を `workspace-write` にすること。
  - `createSession` で `sandboxMode` 省略時のフォールバックも `workspace-write` にすること（現状 `read-only`）。
  - 利用者が明示的に `read-only` / `danger-full-access` を選べることは維持すること。

- **REQ-S2: セッション選択ボタンに権限モードを表示する**
  - 一覧の各セッション選択ボタンに、そのセッションの `sandbox_mode`（表示名は `read-only` / `workspace-write` / `danger-full-access` のいずれか）を含めること。
  - データ源（仮）: 一覧 API に `sandbox_mode` があればそれを使う。無ければ作成時に選んだモードを SPA が session id ごとに保持し、一覧描画時にマージする。リロード後も可能な範囲で復元する（例: `localStorage`）。どうしても不明なときは `unknown` と表示する。 — `backlog:b732de27-5d66-45b9-a0d1-1ad057dde639`
  - API を拡張して返す方針に切り替える場合は、本 REQ の表示契約は維持し、保持層を薄くしてよい。

- **REQ-S3: セッション ID 表示を先頭 4 文字に短縮する**
  - 選択ボタン上の ID 表示は、元 ID の **先頭 4 文字**のみとすること（例: `a1b2cdef-....` → `a1b2`）。
  - 破棄ボタンの `aria-label` 等、アクセシビリティ用にはフル ID を残してよい（利用者向け可視ラベルは短縮）。
  - 実際の API 呼び出し・内部 state はフル ID のまま変更しないこと。

- **REQ-S4: 起動順の追番を先頭に付与する**
  - 同一ワークスペースのセッション一覧を **作成が古い順（起動順）** に並べ、先頭に `1.` `2.` `3.` … の追番を付けること。
  - 並びのキー（仮）: `created_at` があれば昇順。無ければ API が返す配列順を起動順とみなす（実装計画で確定し、テストで固定する）。
  - 表示例（文言の細部は実装で調整可）: `2. a1b2 (workspace-write / active)`  
    （追番・短縮 ID・権限モード・status。`work_dir` のフルパスをボタンに出し続ける必要は無いが、出してもよい。）

- **REQ-S5: スタンドアロン判定に基づく Push オン／オフ導線**
  - **対象は発見性ではない。** 起動コンテキスト（当該アプリ vs 通常ブラウザ）に応じたボタン表示と、押下時の確定動作を直すこと。
  - **スタンドアロン（当該アプリ）判定は可能**であり、本仕様で用いること。判定（実装でヘルパにまとめてよい）:
    1. `window.matchMedia("(display-mode: standalone)").matches` が true、または
    2. iOS Safari 向けに `(navigator as { standalone?: boolean }).standalone === true`
    - 上記いずれかなら **スタンドアロン起動**とみなす。それ以外は **通常ブラウザ**。
  - **通常ブラウザ（非スタンドアロン）**:
    - Push 有効時は **「通知をオン」** を出す。
    - 「通知をオン」押下は **成功させない**。明確なエラー（例: ホーム画面のアプリから開いてください、等）を表示すること。
    - **「通知をオフ」は出さない**（仮。PWA で購読済みの端末がタブで開いた場合も同様）— `backlog:ee2cd2dd-ba21-4da4-8ebf-e5e0b5525860`
  - **スタンドアロン（当該アプリ）**:
    - 起動時に `PushManager.getSubscription()`（または同等）で購読を同期する。購読中なら **「通知をオフ」**、未購読なら **「通知をオン」**。
    - **オン**: 既存どおり購読＋サーバ POST を完了できること（iOS はホーム画面 PWA 前提の既存制約を維持）。
    - **オフ押下後の確定処理**:
      1. （仮）確認または同等の確定ステップ — `backlog:60caeae4-65e1-422e-88e8-81bb0530f5a4`
      2. ブラウザ側 `unsubscribe`
      3. サーバ側 `DELETE /api/web/push/subscriptions`
      4. 成功後、UI を **「通知をオン」** へ更新
    - **失敗時**: サイレント成功にしない。エラー表示し、購読中表示を維持する。
    - **成功のフィードバック**: 文言変化は必須（短い成功メッセージは任意）。

### 2.2 任意要件 (Nice to Have)

- **REQ-SO1: 短縮 ID の衝突時ヒント**
  - 同一一覧で先頭 4 文字が衝突したら、表示桁を増やす、または title 属性にフル ID を載せる。
- **REQ-SO2: 選択中セッションの強調**
  - 現在開いているセッションのボタンを視覚的に区別する。

### 2.3 制約・対象外

- Cursor CLI への権限フラグマッピング（`args.go`）の変更は対象外。
- agentd / arctic-tern のセッション永続スキーマ変更は、一覧に `sandbox_mode` が無い場合の **必須対応ではない**（SPA 保持で足りる）。拡張する場合は backlog 決着後。
- Playwright E2E 基盤の導入は対象外。検証は Vitest（＋必要なら既存 web 統合の回帰）とする。
- Slack 通知のオン／オフ UI は対象外（本 REQ-S5 は Web Push）。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart TB
  Form["NewSessionForm 既定 workspace-write"] --> Create["createSession"]
  Create --> List["sessions 一覧"]
  List --> Label["追番 + ID先頭4 + sandbox_mode + status"]
  Det["isStandalone()"] -->|yes| AppMode["購読同期 → オン/オフ"]
  Det -->|no| TabMode["常に「通知をオン」→ 押下はエラー"]
  AppMode --> Off["オフ押下 → 確定 → unsubscribe+DELETE"]
```

1. **既定値**: `NewSessionForm` と `sessions.ts` のフォールバックを `workspace-write` に変更。単体テストの期待値を更新。
2. **ラベル生成**: 純関数（例: `formatSessionListLabel(sess, index)`）を切り出し、追番・先頭 4 文字・権限モードを組み立てる。Vitest で固定。
3. **権限モードの保持**: 一覧 API を確認し、無ければ create 時に map を更新。破棄時はエントリ削除。
4. **並び**: `created_at` または安定した起動順でソートしてから map で index+1 を付与。
5. **Push UI**: `isStandalone()` ヘルパを追加。非スタンドアロンはオン押下でエラー。スタンドアロンのみ購読同期とオフ確定導線（確認ステップ仮）。Vitest で分岐・エラー・オフ成功／失敗を固定する。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **既定が workspace-write**
   1. ワークスペースを開く。
   2. 新規セッションフォームの権限モード初期値が `workspace-write` である。
   3. そのまま作成すると、作成リクエストの `sandbox_mode` が `workspace-write` である。
2. **一覧ラベル**
   1. 同一ワークスペースでセッションを 2 つ作成する（例: 1 つ目 workspace-write、2 つ目 read-only）。
   2. 選択ボタンが起動順に `1. <先頭4> (... / ...)`、`2. <先頭4> (... / ...)` となり、それぞれ権限モードが見える。
   3. 表示 ID は 4 文字で、破棄や送受信は従来どおり動く。
3. **通常ブラウザのオン**
   1. 非スタンドアロンで開く（`display-mode` が browser）。
   2. 「通知をオン」が出る。
   3. 押すとエラーになり、購読は成立しない。
4. **スタンドアロンのオフ確定**
   1. スタンドアロンで開き、購読する（または既存購読を同期して「通知をオフ」が出る）。
   2. 「通知をオフ」を押す → 確定ステップ（仮）→ unsubscribe + DELETE。
   3. 「通知をオン」に戻りエラーなし。失敗時はエラー＋購読中のまま。
5. **回帰**: 明示的に read-only を選んで作成できる。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-S1 | Vitest: `NewSessionForm` / `App` / `sessions.createSession` の既定値 |
| REQ-S2〜S4 | Vitest: ラベル関数＋ `App` のセッション一覧 DOM（`getByRole` / testid） |
| REQ-S5 | Vitest: `isStandalone` 分岐、非standalone のオン押下エラー、standalone の購読同期／オフ成功・失敗 |
| ビルド | 下記 |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. Web チャット／Push 統合の回帰:
   `scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebPush"`

※ Playwright E2E は未導入のため必須としない。GUI の主証拠は Vitest。README 追記は本 REQ-S5 の必須ではない。

---

## 6. 仮の決定・確認事項

- **仮の決定**: 一覧に `sandbox_mode` が無ければ SPA が保持し、不明時は `unknown`。 — `backlog:b732de27-5d66-45b9-a0d1-1ad057dde639`
- **仮の決定**: 「上位 4 桁」はセッション ID 文字列の **先頭 4 文字**（16 進前提の桁数ではなく文字数）。
- **仮の決定**: 追番はワークスペース内・作成古い順の 1 始まり。
- **仮の決定**: スタンドアロン時の通知オフは押下後に確認（または同等の確定ステップ）を経てから解除する。 — `backlog:60caeae4-65e1-422e-88e8-81bb0530f5a4`
- **仮の決定**: 「通知をオフ」表示と解除導線はスタンドアロンのみ。通常ブラウザは「通知をオン」のみで押下はエラー。 — `backlog:ee2cd2dd-ba21-4da4-8ebf-e5e0b5525860`
- **決定**: PWA／スタンドアロン判定は `display-mode: standalone` と iOS `navigator.standalone` で行う（本仕様で採用）。
