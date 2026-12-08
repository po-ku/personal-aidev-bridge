# 003: Slack 通知への設定ベース・メンション追加

> **関連**: [003-SlackSessionThreadNotify.md](../../feat-skill-close/ideas/003-SlackSessionThreadNotify.md)（セッションスレッド通知）、far-knowledge `slack-session-notify`  
> **現状コード**: `shared/libs/go/slacknotify/notifier.go`（親／返信の本文組み立て）、`features/web/internal/config/config.go`（`slack_*` キー）、`settings/example/web.yaml`

## 1. 背景 (Background)

ターン完了／失敗の Slack 通知は、共通チャネルのセッションスレッドへ投稿されるが、本文はプレーンテキストのみで **メンションが無い**。チャネルを見ていないと気づきにくく、特定の運用者へ確実に知らせたい。

現状の Slack 設定は `settings/web.yaml` の `slack_channel_id` 等と Bot Token env のみで、メンション用のキーも UI も無い。本仕様では **設定ファイルからメンション対象を指定し、通知本文に付与する**。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-M1: 設定でメンション対象ユーザーを指定できる**
  - `settings/web.yaml`（および `settings/example/web.yaml`）に、Slack **ユーザー ID** のリストを持てること。キー名（仮）: `slack_mention_user_ids`（文字列配列）。 — `backlog:e47d86bc-a28f-4da0-8461-fbd71a51456b`（設定媒体の仮決定） / `backlog:4c7c9018-a349-4ffe-806e-6dd6d5680a13`（種別の仮決定）
  - 空配列または未設定のとき、現行どおりメンション無し（既存挙動を壊さない）。
  - 値は Slack のメンバー ID（例: `U012ABCDEF`）とする。表示名や `@name` 文字列は受け付けない（不正なら起動時または読み込み時にエラー／警告し、実装計画で固定）。

- **REQ-M2: 通知本文の先頭にメンションを付与する**
  - 設定された各 ID を Slack 記法 `<@USER_ID>` に変換し、メッセージ先頭に空白区切りで付けること。
  - 付与箇所（仮）: **親メッセージとターン返信の両方**。 — `backlog:994c6e66-3166-4536-a2f8-5f4faae5be06`
  - 例（返信）: `<@U111> <@U222>\nTurn completed\nSession S1: ...\nhttps://...`

- **REQ-M3: 既存の Slack 有効条件・FanOut を維持する**
  - トークン未設定／`slack_channel_id` 空のときは従来どおり Slack 無効。メンション設定だけでは有効化しない。
  - Web Push との独立配信、スレッド再利用（チャネル一致時のみ）は変更しない。
  - Bot Token をログに出さない既存制約を維持する。

- **REQ-M4: 設定の配線**
  - `features/web` の config 読み込み → `slacknotify.Notifier` へメンション一覧を渡すこと。
  - 本文組み立ては `shared/libs/go/slacknotify` 内に閉じ、feature 間 import を増やさないこと。

### 2.2 任意要件 (Nice to Have)

- **REQ-MO1: `@channel` / `@here` フラグ**
  - 例: `slack_mention_channel: false` / `slack_mention_here: false`。true のとき `<!channel>` / `<!here>` をプレフィックスに含める。 — `backlog:4c7c9018-a349-4ffe-806e-6dd6d5680a13`
- **REQ-MO2: Web UI からのメンション編集**
  - SPA 設定画面。本仕様の Must 外。 — `backlog:e47d86bc-a28f-4da0-8461-fbd71a51456b`
- **REQ-MO3: 失敗時のみメンション**
  - `turn_failed` のときだけ付ける。Must の「両方常時」と排他なので、採用するなら backlog 決着後に REQ-M2 を更新する。

### 2.3 制約・対象外

- Slack inbound（返信のエージェント入力化）は対象外。
- ユーザー名解決（表示名 → ID）の Slack API 呼び出しは対象外（設定には ID を書く）。
- Incoming Webhook への回帰はしない。
- Web Push の文言・購読 UI は変更しない。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart LR
  YAML["web.yaml\nslack_mention_user_ids"] --> Cfg["features/web config"]
  Cfg --> N["slacknotify.Notifier"]
  N --> Pref["mentionPrefix()"]
  Pref --> Parent["parentText"]
  Pref --> Reply["turn reply text"]
  Parent --> API["chat.postMessage"]
  Reply --> API
```

1. **Config**: `Config` に `SlackMentionUserIDs []string`（yaml: `slack_mention_user_ids`）を追加。example にコメント付き空配列を載せる。
2. **Notifier**: `MentionUserIDs []string`（または構築時に正規化したプレフィックス文字列）を保持。`mentionPrefix()` が `<@ID>` を連結し、空なら空文字。
3. **本文**: `parentText` と返信組み立ての先頭にプレフィックス＋改行（または空白）を付与。単体テストでモック `PostMessage` の `text` を検証。
4. **配線**: `features/web/main.go` で Notifier 生成時に config の ID リストを渡す。
5. **バリデーション（仮）**: 空要素は無視。明らかに不正な文字（空白・`<` 等）を含む ID は拒否またはスキップ（実装計画で固定しテストする）。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **未設定時は現行どおり**
   1. `slack_mention_user_ids` を書かない（または `[]`）。
   2. Slack 有効でターン完了すると、親／返信に `<@` が含まれない。
2. **ユーザー ID を設定したとき**
   1. `slack_mention_user_ids: ["U111", "U222"]` を設定して `bin/web` を起動する。
   2. ターン完了の親（初回）と返信の本文先頭に `<@U111> <@U222>` が付く。
3. **Slack 無効時**
   1. メンションだけ設定し、token / channel を空のまま起動する。
   2. プロセスは起動し、Slack API へは送らない（メンション設定だけでは有効化しない）。
4. **回帰**: スレッド再利用・チャネル変更時の新規スレッド・Web Push は従来どおり。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-M1 | 単体: config が `slack_mention_user_ids` を読む／example にキーがある |
| REQ-M2 | 単体: `slacknotify` の `Notify` が親・返信 text 先頭に `<@…>` を付ける／空設定では付かない |
| REQ-M3 | 既存 Slack 無効・有効の統合／単体の回帰 |
| REQ-M4 | 配線後の単体または web 起動パスで Notifier に ID が渡ること |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. Web／Slack 通知の回帰:
   `scripts/process/integration_test.sh --categories "web" --specify "WebSlack|WebPush|WebChat"`

---

## 6. 仮の決定・確認事項

- **仮の決定**: 設定媒体は `settings/web.yaml`（＋ example）。Web UI は対象外。 — `backlog:e47d86bc-a28f-4da0-8461-fbd71a51456b`
- **仮の決定**: メンションは親メッセージとターン返信の両方に付ける。 — `backlog:994c6e66-3166-4536-a2f8-5f4faae5be06`
- **仮の決定**: Must は Slack ユーザー ID リストのみ。`@channel` / `@here` は任意。 — `backlog:4c7c9018-a349-4ffe-806e-6dd6d5680a13`
- **仮の決定**: キー名は `slack_mention_user_ids`（文字列配列）。
