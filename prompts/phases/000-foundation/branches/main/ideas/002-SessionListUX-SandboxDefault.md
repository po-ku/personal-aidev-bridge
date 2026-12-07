# 002: セッション一覧 UX と権限モード既定の変更

> **関連**: [001-WebChatAndStreaming.md](../../feat-core/ideas/001-WebChatAndStreaming.md)（セッション作成・権限モード）、[003-PWAAndWebPushNotifications.md](../../feat-core/ideas/003-PWAAndWebPushNotifications.md) / [005-DeviceWebPushSetup.md](../../feat-push-notification/ideas/005-DeviceWebPushSetup.md)（通知トグル）  
> **現状コード**: `features/web/web/src/components/NewSessionForm.tsx`（既定 `read-only`）、`features/web/web/src/api/sessions.ts`（`createSession` 既定 `read-only`）、`features/web/web/src/App.tsx`（一覧ボタンがフル ID、Push トグルはハンバーガー内）

## 1. 背景 (Background)

モバイル Web UI のセッション操作で、次の使い勝手の問題がある。

1. **権限モードの既定が `read-only`** のため、毎回 `workspace-write` に切り替えないと編集できるエージェントにならない（日常利用の主経路とズレる）。
2. **セッション選択ボタン**に権限モードが出ないため、どのセッションがどの権限か判別できない。
3. **セッション ID が長く**、一覧で識別しづらい。短いプレフィックスだけで足りる。
4. **起動（作成）順が分からない**ため、複数セッション時にどれが新しい／古いかが追いにくい。先頭に追番が欲しい。
5. **通知オフは「ボタンを押したあとの動作／確定までの導線」が弱い**。メニュー内に「通知をオフ」はあるが、押下後にブラウザ購読解除とサーバ DELETE がきちんと完了したか分かりにくく、また起動時に既存購読を UI 状態へ同期していないため、オフ操作に入れない／押しても効いていないように見えることがある（発見性の問題ではない）。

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

- **REQ-S5: 通知オフ押下時の動作と確定導線を正しくする**
  - **対象は発見性ではない。** 「通知をオフ」ボタンを押してからオフが確定するまでの振る舞いを直すこと。
  - **起動時同期**: Push 有効時、ページ／アプリ起動で `PushManager.getSubscription()`（または同等）を見て、既存購読があれば UI を購読中（ボタン文言 **「通知をオフ」**）にすること。未同期のまま常に「通知をオン」と出してオフ導線に入れない状態を禁止する。
  - **オフ確定の処理**: 「通知をオフ」押下後、次を完了すること。
    1. （仮）確認または同等の確定ステップを経る — `backlog:60caeae4-65e1-422e-88e8-81bb0530f5a4`
    2. ブラウザ側 `pushManager` 購読の `unsubscribe`
    3. サーバ側 `DELETE /api/web/push/subscriptions`（endpoint 付き）
    4. 成功後、UI を未購読（**「通知をオン」**）へ更新する
  - **失敗時**: サイレント成功にしない。解除に失敗したらエラーを表示し、購読中表示のまま残すこと。
  - **成功のフィードバック**: オフ確定後、利用者が完了を認識できること（文言変化必須。短い成功メッセージは任意）。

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
  Boot["起動時 getSubscription"] --> State["購読中なら「通知をオフ」"]
  State --> Press["通知をオフ 押下"]
  Press --> Confirm["確定ステップ（仮）"]
  Confirm --> Disable["unsubscribe + DELETE"]
  Disable --> Done["UI を「通知をオン」へ"]
```

1. **既定値**: `NewSessionForm` と `sessions.ts` のフォールバックを `workspace-write` に変更。単体テストの期待値を更新。
2. **ラベル生成**: 純関数（例: `formatSessionListLabel(sess, index)`）を切り出し、追番・先頭 4 文字・権限モードを組み立てる。Vitest で固定。
3. **権限モードの保持**: 一覧 API を確認し、無ければ create 時に map を更新。破棄時はエントリ削除。
4. **並び**: `created_at` または安定した起動順でソートしてから map で index+1 を付与。
5. **通知オフ**: 起動時に購読状態を同期。オフ押下 → 確定ステップ（仮）→ `disableBrowserPush`（ブラウザ解除＋サーバ DELETE）→ 成功時のみ未購読 UI。失敗はアラート表示。Vitest で同期・オフ成功／失敗を固定する。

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
3. **通知オフの押下〜確定**
   1. Push 有効環境で購読する（または既存購読がある状態でアプリを開き直す）。
   2. UI が購読中（「通知をオフ」）であることを確認する。
   3. 「通知をオフ」を押す → 確定ステップ（仮）を経る → ブラウザ購読とサーバ登録が消える。
   4. ボタンが「通知をオン」に戻り、エラーが出ていない。
   5. （失敗系）サーバ DELETE 等を失敗させた場合、エラーが表示され購読中のまま残る。
4. **回帰**: 明示的に read-only を選んで作成できる。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-S1 | Vitest: `NewSessionForm` / `App` / `sessions.createSession` の既定値 |
| REQ-S2〜S4 | Vitest: ラベル関数＋ `App` のセッション一覧 DOM（`getByRole` / testid） |
| REQ-S5 | Vitest: 起動時購読同期、オフ押下→`disableBrowserPush`、成功時文言変化、失敗時エラー／購読維持 |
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
- **仮の決定**: 通知オフは押下後に確認（または同等の確定ステップ）を経てから解除する。発見性改善や README 案内は本仕様の主目的にしない。 — `backlog:60caeae4-65e1-422e-88e8-81bb0530f5a4`
