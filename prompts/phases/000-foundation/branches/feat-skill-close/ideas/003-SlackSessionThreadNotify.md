# 003: Slack セッションスレッド通知（ターンコメント）

> **前提**: [003-PWAAndWebPushNotifications.md](../../feat-core/ideas/003-PWAAndWebPushNotifications.md)（`shared/libs/go/notify` とターン完了トリガ）、[000-ModuleAndDirectoryArchitecture.md](../../feat-core/ideas/000-ModuleAndDirectoryArchitecture.md)（REQ-O1 / `features/slack` 枠）  
> **仮の決定**: outbound 配置 — `backlog:a1e0ec85-bd84-4104-b8ef-64c025dcce87`  
> **先送り**: Slack inbound — `backlog:35beae9e-c00b-4e9d-94b6-8084ed98b944`  
> **決着**: 投稿先は全セッション共通の単一チャネル — `backlog:613c3187-d491-4ea1-95cf-c70c6d035167`

## 1. 背景 (Background)

ターン完了／失敗の通知は Web Push（`features/web`）で届くが、チーム共有のチャットには流れない。運用者はモバイル Push に加え、Slack 上でも「どのセッションか」「どのターンか」を追いたい。

Slack では **セッション単位でスレッドを立て、ターン（tern / turn）ごとにスレッド内コメントを付ける**と、履歴がセッション単位にまとまり読みやすい。スレッド ID（`thread_ts`）は `chat.postMessage` 応答から取得する必要があるため、Incoming Webhook だけでは足りず **Bot Token 等の API 認証情報**が必須になる。

既存の `notify.Event` / `Notifier` を再利用し、Web Push と同じターン完了トリガから Slack へも配信する。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-S1: セッションごとに Slack スレッドを作成する**
  - ある `(work_dir, session_id)` について、まだスレッドが無い状態で最初の通知が来るとき、設定チャネルへ親メッセージを投稿し、応答の `ts` をスレッド ID として永続化する。
  - 親メッセージには少なくとも `session_id` と（あれば）`work_dir` を含め、人が見てセッションを識別できること。

- **REQ-S2: ターンごとにスレッドへコメントする**
  - `notify.EventKind` が `turn_completed` / `turn_failed` のとき、既存スレッドへ返信（`thread_ts` 付き投稿）する。
  - 本文は既存の `Event.Title()` / `Event.Body()`（または同等の要約）を用い、成否が区別できること。
  - 同一セッションの 2 回目以降の通知は、新しい親メッセージを作らず同じスレッドへ付けること。

- **REQ-S3: Slack Web API と Bot Token**
  - 投稿には Slack Web API（最低 `chat.postMessage`）を使うこと。
  - Bot User OAuth Token（例: `xoxb-...`）を **環境変数**から読み、ログやエラー文にトークンを出力しないこと。
  - トークン未設定時は Slack 通知を無効化し、プロセスはグレースフルに起動できること（Web Push のみ等、他チャネルは影響しない）。

- **REQ-S4: 設定（全セッション共通の単一チャネル）**
  - 投稿先は **全セッション共通の単一チャネル**とする（work_dir / セッションごとのチャネル切替はしない）。`backlog:613c3187-d491-4ea1-95cf-c70c6d035167`
  - チャネル ID とトークン環境変数名を設定ファイル（仮: `settings/slack.yaml`、または `settings/web.yaml` の slack セクション）で指定できること。
  - トークン env 名の既定は `PAB_SLACK_BOT_TOKEN`。

- **REQ-S5: スレッド ID の永続化**
  - `(work_dir, session_id) → thread_ts`（および投稿先 `channel`）をローカルファイルへ永続化し、プロセス再起動後も同じスレッドへ続きを書けこと。
  - 保存先は gitignore 対象（例: `settings/slack_threads.yaml`）。原子的書き込みとする。

- **REQ-S6: 既存 notify 契約との統合**
  - `notify.Notifier` を実装し、現行の `features/web` SSE プロキシ（ターン `result` / `error`）から Fan-out で呼べること。
  - Web Push と Slack の成否は互いに独立（片方の失敗がもう片方を止めない）。Fan-out は各 Notifier のエラーを集約して返すか、個別にログして継続するかを実装計画で固定する（最低限、片方が落ちても他方は送信を試みること）。

- **REQ-S7: 依存境界**
  - `features/*` → `shared/libs/go/*` の一方向を守ること。feature 間 import は禁止。
  - 仮配置: Slack outbound クライアント／Notifier／スレッドストアは `shared/libs/go` 配下（例: `shared/libs/go/slacknotify`）、配線は `features/web`。`features/slack`（`bin/slack`）は本仕様では新設・実装しない（inbound 先送り `backlog:35beae9e-c00b-4e9d-94b6-8084ed98b944` / 配置仮決定 `backlog:a1e0ec85-bd84-4104-b8ef-64c025dcce87`）。

### 2.2 任意要件 (Nice to Have)

- **REQ-SO1: 疎通確認用のテスト投稿**
  - 設定済みなら親メッセージ＋1 返信を送る CLI または HTTP エンドポイント（認証付き）を提供する。

- **REQ-SO2: スレッド親へのディープリンク**
  - Web UI のディープリンク（`work_dir` + `session`）を親メッセージに含める。

### 2.3 制約事項・対象外

- Slack からのメッセージ受信・スレッド返信のエージェント入力化（inbound）は対象外。
- Slack Socket Mode / Events API / 対話型 Bot UI は対象外。
- Incoming Webhook のみの実装は、スレッド ID 取得・管理の要件を満たさないため採用しない。
- トークン・チャネル ID・スレッドマップをリポジトリへコミットしない。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
sequenceDiagram
    participant Web as features/web<br/>SSE proxy
    participant Fan as notify.FanOut
    participant Push as WebPushNotifier
    participant Slack as slacknotify.Notifier
    participant Store as ThreadStore
    participant API as Slack Web API

    Web->>Fan: Notify(turn_completed/failed)
    Fan->>Push: Notify(ev)
    Fan->>Slack: Notify(ev)
    alt no thread for (work_dir, session_id)
        Slack->>API: chat.postMessage (parent)
        API-->>Slack: ts
        Slack->>Store: save thread_ts
    end
    Slack->>API: chat.postMessage (thread_ts)
```

1. **`shared/libs/go/notify`**
   - 既存 `Event` / `Notifier` / `NopNotifier` を維持。
   - 複数チャネル向けに `FanOut`（または同等）を追加し、登録された各 `Notifier` へ順に（または並列に）配信する。

2. **`shared/libs/go/slacknotify`（名称は実装計画で確定）**
   - `Client`: `chat.postMessage` を HTTP で呼ぶ。`http.Client` 差し替え可能にし、単体テストは `httptest.Server` でモックする。
   - `ThreadStore`: `(work_dir, session_id)` キーで `channel` / `thread_ts` を YAML 等に永続化。
   - `Notifier`: `notify.Notifier` 実装。未設定トークン時は no-op 相当、または生成側で FanOut に載せない。

3. **`features/web` 配線**
   - 起動時に VAPID 有効なら WebPush、Slack トークン有効なら SlackNotifier を FanOut に載せる。
   - 投稿先 `channel_id` はプロセス全体で 1 つ（全セッション共通）。
   - 設定キー例（仮）:
     - `slack_config_path` または web.yaml 内 `slack:`
     - `bot_token_env`, `channel_id`, `threads_path`

4. **Slack App 側（運用）**
   - Bot Token に少なくとも `chat:write`（必要なら対象チャネルへの招待）。
   - スレッド ID は API 応答の `ts` を用いる。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **トークン未設定時のグレースフル起動**
   1. Slack Bot Token 環境変数を設定せずに `bin/web` を起動する。
   2. プロセスは正常起動し、既存の Web Push（設定済みなら）は従来どおり動く。
   3. ターン完了しても Slack API へは一切リクエストしない。

2. **セッション初回通知でスレッド作成**
   1. モック Slack API（`httptest.Server`）と有効な Bot Token・チャネル ID を用意する。
   2. 未知の `(work_dir, session_id)` で `turn_completed` を Notify する。
   3. モックが親メッセージ用 `chat.postMessage`（`thread_ts` なし）を 1 回受け、応答 `ts` がスレッドストアに保存される。
   4. 続けて同じセッションでスレッド返信用 `chat.postMessage`（`thread_ts` 付き）が送られる。

3. **同一セッションの 2 ターン目は同じスレッドへコメント**
   1. シナリオ 2 の後、同じ `(work_dir, session_id)` で再度 Notify する。
   2. 親メッセージは増えず、保存済み `thread_ts` 付きの返信のみが追加される。

4. **プロセス再起動後もスレッド継続**
   1. スレッドマップをディスクに書いた状態で Notifier / Store を再生成する。
   2. 同じセッションへ Notify すると、新規親ではなく既存 `thread_ts` へ返信する。

5. **失敗ターンもスレッドへ区別してコメント**
   1. `turn_failed` を Notify する。
   2. スレッド内コメントのタイトル／本文から失敗であることが分かる。

6. **トークンがログに出ない**
   1. 故意に API エラーを起こしても、ログ・エラー文字列に Bot Token が含まれない。

---

## 5. テスト項目 (Testing for the Requirements)

### 5.1 要件と検証テストの対応表

| 要件 ID | 検証内容 | テスト種別 | 対象ファイル / 検証手段（想定） |
| --- | --- | --- | --- |
| REQ-S1 / S2 | 初回親投稿＋返信、2 回目は thread_ts のみ | Go 単体 | `shared/libs/go/slacknotify/*_test.go` |
| REQ-S3 | トークン未設定スキップ・秘匿 | Go 単体 | 同上 |
| REQ-S4 / S5 | 設定読込・スレッドマップ永続化／再読込 | Go 単体 | `ThreadStore` テスト |
| REQ-S6 | FanOut で WebPush と独立配信 | Go 単体 | `shared/libs/go/notify` FanOut テスト、`features/web` 配線テスト |
| REQ-S7 | モジュール境界（feature 間 import なし） | 統合 | `tests/integration/repo/module_layout_test.go` |
| シナリオ横断 | web 起動〜通知経路の回帰 | 統合 | `tests/integration/web/` に Slack モック付きケース（新規または既存 push 系の拡張） |

### 5.2 ビルド・全体検証

1. **ビルド＋単体テスト**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **統合テスト（モジュール境界）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo" --specify "TestModuleLayout|module_layout"
   ```

3. **統合テスト（web 通知経路・Slack 関連）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "Slack|Notify|Push"
   ```

影響カテゴリは `repo`（境界）と `web`（配線・通知トリガ）に限定する。`agentd` は本仕様で変更しない想定のため含めない（変更が入った場合のみ追加）。
