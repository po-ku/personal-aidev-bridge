# 002-SlackNotifyMentions

> **Source Specification**: [003-SlackNotifyMentions.md](../ideas/003-SlackNotifyMentions.md)  
> **前提**: `shared/libs/go/slacknotify`、`features/web` FanOut 配線、既存統合 `TestWebSlackNotify_*`  
> **決着**: 設定キーは `slack_mention_user_ids` のみ — `backlog:4c7c9018-a349-4ffe-806e-6dd6d5680a13`  
> **決着**: 設定媒体は `web.yaml` のみ — `backlog:e47d86bc-a28f-4da0-8461-fbd71a51456b`；付与は親＋返信 — `backlog:994c6e66-3166-4536-a2f8-5f4faae5be06`  
> **本計画対象外**: REQ-MO1 Web UI、REQ-MO2 失敗時のみ、`@channel`/`@here`

## Goal Description

`settings/web.yaml` の `slack_mention_user_ids` で指定した Slack ユーザー ID を、セッションスレッドの親メッセージとターン返信の本文先頭に `<@USER_ID>` として付与する。未設定／空配列では現行どおりメンション無し。メンション設定だけでは Slack を有効化しない。

## User Review Required

None.（URR 1 付与箇所＝両方、URR 2 設定媒体＝YAML のみ、を現状案どおり決着済み。）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-M1: `slack_mention_user_ids` のみ／空なら無し／ID のみ | `features/web/internal/config` + example/README |
| REQ-M2: `<@ID>` を親・返信先頭に空白区切り | `shared/libs/go/slacknotify` `mentionPrefix` / `Notify` / `parentText` |
| REQ-M3: 有効条件・FanOut・トークン非ログ維持 | `features/web/main.go`（有効条件変更なし）+ 既存統合回帰 |
| REQ-M4: config → Notifier 配線、組み立ては slacknotify 内 | `main.go` + `Notifier.MentionUserIDs` |
| REQ-MO1 / MO2 | **本計画では実装しない** |
| 検証シナリオ 1〜4 | Verification Plan（単体＋統合） |
| 制約: inbound／表示名解決／@channel 対象外 | 変更範囲外 |

## Proposed Changes

依存関係順・**テスト先行（TDD）**。各節で `_test.go` を実装より先に書き、レッドを確認してから本番コードを足す。

### 1. Config: `slack_mention_user_ids`

#### [MODIFY] `features/web/internal/config/config_test.go`

*   **Description**: メンション ID の読取・正規化・不正拒否をテーブル駆動で固定する。
*   **ケース**:
    1. `TestLoad_SlackMentionUserIDs`: YAML に
       ```yaml
       slack_mention_user_ids: ["U111AAA", " U222BBB ", "", "U333CCC"]
       ```
       → `cfg.SlackMentionUserIDs` は `[]string{"U111AAA", "U222BBB", "U333CCC"}`（前後空白 trim、空要素スキップ、順序維持）。
    2. `TestLoad_ValidFile` 期待に `len(cfg.SlackMentionUserIDs) == 0` を追加（キー省略時 nil/空）。
    3. `TestLoad_SlackMentionUserIDs_Invalid`: 次をそれぞれ単独で入れたとき `Load` が error（error 文に問題の値を含めてよいが token は関係なし）:
       - `"@alice"`
       - `"U12 34"`（空白内包）
       - `"<@U111>"`
       - `"here"`
       - `"C0123"`（チャネル ID。ユーザー ID ではない）
    4. `TestLoad_SlackOverrides` に `slack_mention_user_ids: ["U999"]` を足し、読めることを断言。

#### [MODIFY] `features/web/internal/config/config.go`

*   **Technical Design**:
    ```go
    type Config struct {
        // ...existing fields...
        SlackAPIURL           string   `yaml:"slack_api_url"`
        SlackMentionUserIDs   []string `yaml:"slack_mention_user_ids"`
        PublicBaseURL         string   `yaml:"public_base_url"`
    }
    ```
*   **Logic**:
    1. `Load` の decode 後、`normalizeSlackMentionUserIDs(cfg.SlackMentionUserIDs)` を呼ぶ。
    2. `normalizeSlackMentionUserIDs(ids []string) ([]string, error)`:
       - 各要素を `strings.TrimSpace`。
       - 空文字はスキップ。
       - 残った値が `isSlackUserID(s)` でなければ `fmt.Errorf("invalid slack_mention_user_ids entry %q: want Slack member ID like U012ABCDEF", s)`。
       - 有効なものを順序どおり新しいスライスに入れる（重複除去はしない）。
    3. `isSlackUserID(s string) bool`:
       - 長さ ≥ 3。
       - 先頭が `U` または `W`（Slack のメンバー／ワークスペースユーザー慣例）。
       - 2 文字目以降は `[A-Z0-9]` のみ（ASCII）。小文字・記号・空白は不可。
    4. `validate` は既存のまま（メンションは normalize 段階で弾く）。メンションの有無は `SlackChannelID`／token の有効条件に影響しない。

---

### 2. Notifier: メンションプレフィックス

#### [MODIFY] `shared/libs/go/slacknotify/notifier_test.go`

*   **Description**: 親・返信への付与と未設定時の非付与を固定する。
*   **ケース**:
    1. `TestNotifier_MentionPrefixOnParentAndReply`:
       - `n.MentionUserIDs = []string{"U111", "U222"}`。
       - 1 回 `Notify`（初回 → 親＋返信）。
       - `posts[0].text`（親）と `posts[1].text`（返信）の **先頭** が `"<@U111> <@U222>\n"` であること（`strings.HasPrefix`）。
       - 既存の Session / work_dir / Title 本文はプレフィックスの後に残ること。
    2. `TestNotifier_NoMentionWhenEmpty`:
       - `MentionUserIDs` が nil または空。
       - 親・返信いずれも `"<@"` を含まない（現行回帰）。
    3. 既存 `TestNotifier_AbsoluteDeepLinkOnParentAndReply` / `FirstTurnCreatesThreadThenReply` は `MentionUserIDs` 未設定のまま通ること（変更不要なら触らない）。
*   **Technical Design（ヘルパ）**:
    ```go
    // newTestNotifier は MentionUserIDs を触らない（ゼロ値）。
    // メンション試験では生成後に n.MentionUserIDs = ... を代入する。
    ```

#### [MODIFY] `shared/libs/go/slacknotify/notifier.go`

*   **Technical Design**:
    ```go
    type Notifier struct {
        Client          *Client
        Store           *Store
        Channel         string
        BaseURL         string
        MentionUserIDs  []string // Slack member IDs; empty = no mentions
        createMu        sync.Mutex
    }

    func mentionPrefix(ids []string) string {
        var parts []string
        for _, id := range ids {
            id = strings.TrimSpace(id)
            if id == "" {
                continue
            }
            parts = append(parts, "<@"+id+">")
        }
        if len(parts) == 0 {
            return ""
        }
        return strings.Join(parts, " ") + "\n"
    }

    func (n *Notifier) withMention(body string) string {
        return mentionPrefix(n.MentionUserIDs) + body
    }
    ```
*   **Logic**:
    1. `Notify` の返信組み立てを  
       `reply := n.withMention(ev.Title() + "\n" + ev.Body() + "\n" + n.sessionURL(ev))` にする。
    2. `parentText` を  
       `return n.withMention(fmt.Sprintf("Session %s\nwork_dir: %s\n%s", ...))` にする。
    3. `mentionPrefix` は config 正規化済みを前提とするが、空要素は防御的にスキップする（再バリデーションはしない。不正 ID は Load で止める）。
    4. 例（返信）:  
       `<@U111> <@U222>\nTurn completed\nSession S1: ...\nhttps://...`

---

### 3. web 配線

#### [MODIFY] `features/web/main.go`

*   **Description**: Slack Notifier 生成時に config の ID リストを渡す。有効条件は変更しない。
*   **Logic**:
    ```go
    if slackEnabled {
        parts = append(parts, &slacknotify.Notifier{
            Client: &slacknotify.Client{
                Token:  slackToken,
                APIURL: strings.TrimSpace(cfg.SlackAPIURL),
            },
            Store:          slacknotify.NewStore(cfg.SlackThreadsPath),
            Channel:        slackChannel,
            BaseURL:        strings.TrimSpace(cfg.PublicBaseURL),
            MentionUserIDs: append([]string(nil), cfg.SlackMentionUserIDs...),
        })
        log.Printf("slack notify enabled (channel=%s)", slackChannel)
    }
    ```
    *   `MentionUserIDs` の有無で `slackEnabled` を変えない。
    *   ログにユーザー ID を出してもよいが、Bot Token は出さない（既存どおり）。メンション ID をログに必須とはしない。

---

### 4. 統合テスト（配線＋本文）

#### [MODIFY] `tests/integration/web/web_slack_notify_test.go`

*   **Description**: config → 実プロセス → mock Slack までのメンション付与と「メンションだけでは有効化しない」を固定する。
*   **ケース**:
    1. `TestWebSlackNotify_MentionsOnParentAndReply`（新規）:
       - `extraYAML` に既存の channel / threads / api_url に加え:
         ```yaml
         slack_mention_user_ids: ["U111AAA", "U222BBB"]
         ```
       - token ありで起動 → 1 ターン完了まで待ち、posts ≥ 2。
       - 親・返信の `text` がいずれも `strings.HasPrefix(..., "<@U111AAA> <@U222BBB>\n")`。
    2. `TestWebSlackNotify_MentionsDoNotEnableWithoutToken`（新規、または既存 Disabled を拡張）:
       - `slack_mention_user_ids: ["U111AAA"]` + `slack_channel_id` あり + `PAB_SLACK_BOT_TOKEN=`。
       - ログに `slack notify disabled`、Slack hits == 0。
    3. 既存 `TestWebSlackNotify_SessionThreadAndReuse` / `DisabledWithoutToken` はメンション無しのまま回帰（触らないか、明示的にキー省略）。

---

### 5. 見本・README

#### [MODIFY] `settings/example/web.yaml`

*   **Logic**: Slack ブロックに次を追加（コメント付き）:
    ```yaml
    # Optional. Slack member IDs to mention on session parent + turn replies (e.g. ["U012ABCDEF"]).
    slack_mention_user_ids: []
    ```

#### [MODIFY] `README.md`（`## Slack 通知（セッションスレッド）`）

*   **更新内容**: 手順 3 の箇条書きに  
  `slack_mention_user_ids: ["U012ABCDEF"]`（任意。空ならメンション無し。親とターン返信の先頭に `<@…>`）を追加。  
  仕様リンクに [003-SlackNotifyMentions.md](prompts/phases/000-foundation/branches/main/ideas/003-SlackNotifyMentions.md) を併記してよい。

#### （任意）`tests/integration/repo/readme_onboarding_test.go`

*   README に `slack_mention_user_ids` を mustContain へ足す場合のみ。必須ではない（Slack 節はオプション機能の説明）。本計画では **必須としない**（README 文言の手動レビュー＋ example キー存在は config／example 側で担保）。

---

## Step-by-Step Implementation Guide

1. **Config テスト（レッド）**:
   *   `config_test.go` に `SlackMentionUserIDs` 読取・不正拒否ケースを追加。
   *   `./scripts/process/build.sh` 相当の単体パスで失敗することを確認（未知フィールドまたは期待不一致）。
2. **Config 実装（グリーン）**:
   *   `Config` に `SlackMentionUserIDs`、`normalizeSlackMentionUserIDs` / `isSlackUserID` を追加。
3. **Notifier テスト（レッド）**:
   *   `TestNotifier_MentionPrefixOnParentAndReply` / `NoMentionWhenEmpty` を追加し失敗を確認。
4. **Notifier 実装（グリーン）**:
   *   `MentionUserIDs`、`mentionPrefix`、`withMention` を追加し親・返信に適用。
5. **配線**:
   *   `features/web/main.go` で `MentionUserIDs` を渡す。
6. **統合テスト（レッド→グリーン）**:
   *   `TestWebSlackNotify_MentionsOnParentAndReply` と token 無し＋メンションありケースを追加し、実装済み配線でグリーンにする。
7. **example / README**:
   *   `settings/example/web.yaml` と README Slack 節を更新。
8. **最終 Verification Plan** を実行する。
9. **総合判定（testing-rules §9）** を本計画書に記録する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   **Log Verification**: `config` / `slacknotify` パッケージの新規・既存単体が PASS。

2. **Integration Tests（Slack 通知）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebSlack"
   ```
   *   **Log Verification**:
       *   `TestWebSlackNotify_MentionsOnParentAndReply` PASS（親・返信先頭に `<@U111AAA> <@U222BBB>\n`）。
       *   `TestWebSlackNotify_MentionsDoNotEnableWithoutToken`（または同等）PASS（hits=0 / disabled ログ）。
       *   既存 `DisabledWithoutToken` / `SessionThreadAndReuse` PASS。
       *   ログに Bot Token 生値が出ないこと（既存断言の維持）。

3. **Integration Tests（推奨・Push／Chat 回帰）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebPush|WebChat"
   ```

4. **E2E Tests**:
   *   **本計画では追加しない。** 理由: SPA／GUI 変更なし。設定は YAML、本文付与はサーバ単体＋ web 統合で証拠を取る。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序
1. `isSlackUserID` / `normalizeSlackMentionUserIDs`（config 単体）
2. `mentionPrefix` / 親・返信付与（slacknotify 単体・httptest）
3. `main` 配線＋実プロセス（web 統合・mock Slack）

#### 観点チェックリスト
| # | 観点 | 本計画 |
|---|------|--------|
| 1 | 正常系 | ID 2 件で親・返信先頭に `<@…> <@…>\n` |
| 2 | 異常系 | 不正 ID で `Load` error；空要素スキップ |
| 3 | 外部連携 | mock `chat.postMessage` の text 断言 |
| 4 | データ | 順序維持・trim |
| 5 | 状態 | メンション有無でスレッド再利用ロジックを変えない |
| 6 | 設定 | キー省略＝無し；メンションだけでは有効化しない |
| 7 | 副作用 | token 非ログ；Push 非干渉 |

#### セルフレビュー結果（§8.4）
1. 網羅性: REQ-M1〜M4 と検証シナリオ 1〜3 を単体／統合でカバー。シナリオ 4 は既存 WebSlack／WebPush 回帰。
2. 証拠の十分性: `HasPrefix` で先頭付与を断言（Contains だけでは不足）。
3. 迂回排除: 実 Notifier／実 `bin/web` 起動パスを通し、プレフィックス関数だけの試験に留めない。
4. 依存: 単体 → 統合の順。GUI E2E 非依存。

### 総合判定プロセス（testing-rules §9）

実装完了後、Verification Plan の全コマンド結果を踏まえ、本節に **総合判定結果** を追記する（スキップ／部分エラー／迂回／token 漏洩／カバレッジ）。

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- `./scripts/process/build.sh` PASS
- `WebSlack` 統合（Disabled / MentionsOnParentAndReply / MentionsDoNotEnableWithoutToken / SessionThreadAndReuse）PASS
- `WebPush|WebChat` 回帰 PASS

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップ | ✅ | なし |
| 2 | 部分エラー | ✅ | なし |
| 3 | 迂回 | ✅ | mock Slack の text `HasPrefix` で実投稿経路を確認 |
| 4 | コンフィグ誤適用 | ✅ | `slack_mention_user_ids` あり＋token 無しで disabled |
| 5 | 順序依存 | ✅ | specify 単独 PASS |
| 6 | カバレッジ | ✅ | REQ-M1〜M4 を単体＋統合で固定 |
| 7 | 外部状態 | ✅ | httptest mock のみ |

#### 判定理由
config 正規化・Notifier 先頭付与・web 配線・統合のメンション有無／無効化をすべて自動証拠で確認した。

## Documentation

#### [MODIFY] `README.md`
*   **更新内容**: Slack 節に `slack_mention_user_ids` の説明を追加。

#### [MODIFY] `settings/example/web.yaml`
*   **更新内容**: `slack_mention_user_ids: []` とコメント。

#### （参照のみ）
*   [003-SlackNotifyMentions.md](../ideas/003-SlackNotifyMentions.md)
