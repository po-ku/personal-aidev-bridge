# 002: セッション一覧 UX と権限モード既定の変更

> **関連**: [001-WebChatAndStreaming.md](../../feat-core/ideas/001-WebChatAndStreaming.md)（セッション作成・権限モード）、[003-PWAAndWebPushNotifications.md](../../feat-core/ideas/003-PWAAndWebPushNotifications.md) / [005-DeviceWebPushSetup.md](../../feat-push-notification/ideas/005-DeviceWebPushSetup.md)（通知トグル）  
> **現状コード**: `features/web/web/src/components/NewSessionForm.tsx`（既定 `read-only`）、`features/web/web/src/api/sessions.ts`（`createSession` 既定 `read-only`）、`features/web/web/src/App.tsx`（一覧ボタンがフル ID、Push トグルはハンバーガー内）

## 1. 背景 (Background)

モバイル Web UI のセッション操作で、次の使い勝手の問題がある。

1. **権限モードの既定が `read-only`** のため、毎回 `workspace-write` に切り替えないと編集できるエージェントにならない（日常利用の主経路とズレる）。
2. **セッション選択ボタン**に権限モードが出ないため、どのセッションがどの権限か判別できない。
3. **セッション ID が長く**、一覧で識別しづらい。短いプレフィックスだけで足りる。
4. **起動（作成）順が分からない**ため、複数セッション時にどれが新しい／古いかが追いにくい。先頭に追番が欲しい。
5. **通知をオフにする操作が分からない**。実装上はハンバーガーメニュー内の「通知をオフ」トグルだが、発見性が低く、導入 README のトラブルシュートにも載っていない。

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

- **REQ-S5: 通知オフの発見性を上げる**
  - Push が有効で購読中のとき、利用者が **「通知をオフ」** に辿れること。少なくとも次のいずれか（推奨は併用）を満たすこと。
    1. ハンバーガー（ナビ）を開けば、購読中はトグル文言が **「通知をオフ」** であることが一目で分かる（既存トグルの維持＋周辺に短い説明文を足してよい）。
    2. README のトラブルシュート（または Web Push 節）に、「通知をオフにするにはメニューを開き『通知をオフ』をタップする」と明記する。
  - トグル自体の購読解除ロジック（`disableBrowserPush`）は既存契約を維持すること。オフ後は「通知をオン」に戻ること。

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
  Push["ナビ内 Push トグル"] --> Off["購読中は「通知をオフ」+ 説明/README"]
```

1. **既定値**: `NewSessionForm` と `sessions.ts` のフォールバックを `workspace-write` に変更。単体テストの期待値を更新。
2. **ラベル生成**: 純関数（例: `formatSessionListLabel(sess, index)`）を切り出し、追番・先頭 4 文字・権限モードを組み立てる。Vitest で固定。
3. **権限モードの保持**: 一覧 API を確認し、無ければ create 時に map を更新。破棄時はエントリ削除。
4. **並び**: `created_at` または安定した起動順でソートしてから map で index+1 を付与。
5. **通知**: トグル周辺に一文の案内を追加し、README トラブルシュートにオフ手順を追記。`TestReadmeOnboarding` に必要ならフレーズ固定を足す。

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
3. **通知オフの辿り方**
   1. Push 有効環境で「通知をオン」し購読する。
   2. メニューを開くと「通知をオフ」が見つかり、タップでオフになる（または README の手順どおりに辿れる）。
4. **回帰**: 明示的に read-only を選んで作成できる。Tailscale／導入 README の必須見出しは壊れない。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-S1 | Vitest: `NewSessionForm` / `App` / `sessions.createSession` の既定値 |
| REQ-S2〜S4 | Vitest: ラベル関数＋ `App` のセッション一覧 DOM（`getByRole` / testid） |
| REQ-S5 | Vitest: 購読中トグル文言（既存強化）＋ README 文言（必要なら `TestReadmeOnboarding`） |
| ビルド | 下記 |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. Web チャット統合の回帰（セッション作成経路）:
   `scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebPush"`

3. README を触る場合:
   `scripts/process/integration_test.sh --categories "repo" --specify "ReadmeOnboarding"`

※ Playwright E2E は未導入のため必須としない。GUI の主証拠は Vitest。

---

## 6. 仮の決定・確認事項

- **仮の決定**: 一覧に `sandbox_mode` が無ければ SPA が保持し、不明時は `unknown`。 — `backlog:b732de27-5d66-45b9-a0d1-1ad057dde639`
- **仮の決定**: 「上位 4 桁」はセッション ID 文字列の **先頭 4 文字**（16 進前提の桁数ではなく文字数）。
- **仮の決定**: 追番はワークスペース内・作成古い順の 1 始まり。
