# 005-SlackSessionThreadNotify

> **Source Specification**: [003-SlackSessionThreadNotify.md](../ideas/003-SlackSessionThreadNotify.md)  
> **前提**: `shared/libs/go/notify`、`features/web` SSE ターン完了トリガ、Web Push Fan 候補  
> **仮決定**: outbound を `shared/libs/go/slacknotify` + web 配線 — `backlog:a1e0ec85-bd84-4104-b8ef-64c025dcce87`  
> **決着**: 全セッション共通の単一チャネル — `backlog:613c3187-d491-4ea1-95cf-c70c6d035167`  
> **先送り（本計画対象外）**: Slack inbound — `backlog:35beae9e-c00b-4e9d-94b6-8084ed98b944`；Nice REQ-SO1 テスト投稿 API

## Goal Description

ターン完了／失敗の `notify.Event` を Slack にも届け、**セッションごとに 1 スレッド**を立て、**ターンごとに同じスレッドへコメント**する。Bot Token + `chat.postMessage` で `thread_ts` を取得・永続化し、Web Push と Fan-out で独立配信する。`features/slack` / inbound は作らない。

## User Review Required

None.（チャネル単一・outbound 配置の仮決定は仕様どおり。覆す場合は実装開始前に指示。）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-S1: セッション初回で親メッセージ→`thread_ts` 永続化 | `slacknotify.Notifier` + `ThreadStore` |
| REQ-S2: ターンごとに `thread_ts` 付き返信；成否区別 | `Notifier.Notify`（`Title()`/`Body()`） |
| REQ-S3: Bot Token・未設定時スキップ・トークン非ログ | `Client` + `features/web/main.go` 配線 |
| REQ-S4: 単一 `channel_id` + env 名設定 | `features/web/internal/config` + `settings/web.yaml` |
| REQ-S5: `(work_dir, session_id)` → スレッド永続化 | `ThreadStore` + `.gitignore` |
| REQ-S6: FanOut・Push/Slack 独立 | `notify.FanOut` + `main.go` |
| REQ-S7: feature 間 import 禁止；`features/slack` 未新設 | `slacknotify` を shared に配置；`module_layout` 回帰 |
| REQ-SO1: テスト投稿 API | **本計画では実装しない**（Nice／先送り） |
| REQ-SO2: 親にディープリンク | 親テキストに `/?work_dir=...&session=...` を含める（`slacknotify` 内で組み立て。`push` 非 import） |
| 検証シナリオ 1〜6 | Verification Plan / 単体・統合テスト対応表 |
| 制約: Webhook のみ不可／秘密をコミットしない | Client は Web API のみ；gitignore + README |

## Proposed Changes

依存関係順・**テスト先行（TDD）**。各節で `_test.go` を実装より先に書く。

### 1. `notify.FanOut`

#### [NEW] `shared/libs/go/notify/fanout_test.go`

*   **Description**: Fan-out の独立配信とエラー集約。
*   **ケース（テーブル駆動）**:
    1. 登録 Notifier 2 つとも呼ばれ、同じ `Event` を受け取る。
    2. 先頭が error を返しても 2 番目は呼ばれ、`errors.Join` 相当で両エラーが `Notify` の戻りに含まれる。
    3. `nil` 要素はスキップ。
    4. 空 FanOut / 全成功 → `err == nil`。

#### [NEW] `shared/libs/go/notify/fanout.go`

*   **Technical Design**:
    ```go
    package notify

    import (
        "context"
        "errors"
    )

    // FanOut delivers each Event to every non-nil Notifier.
    // Failures do not stop later notifiers; errors are joined.
    type FanOut []Notifier

    func (f FanOut) Notify(ctx context.Context, ev Event) error {
        var errs []error
        for _, n := range f {
            if n == nil {
                continue
            }
            if err := n.Notify(ctx, ev); err != nil {
                errs = append(errs, err)
            }
        }
        return errors.Join(errs...)
    }
    ```
*   **Logic**: 順次呼び出し（並列はしない。順序は Push → Slack を `main` のスライス順で固定）。片方が落ちても他方は必ず試行する。

---

### 2. Slack Web API クライアント

#### [NEW] `shared/libs/go/slacknotify/client_test.go`

*   **Description**: `httptest.Server` で `chat.postMessage` をモック。
*   **ケース**:
    1. 親投稿: body JSON に `channel`/`text` があり `thread_ts` が空またはキー無し。Authorization `Bearer <token>`。応答 `{"ok":true,"ts":"111.222"}` → 戻り `"111.222"`。
    2. 返信: `thread_ts` がリクエストに含まれる。
    3. `ok:false` → error（`error` フィールド文言）。error 文字列・`fmt` 出力に **token を含めない**。
    4. HTTP 5xx → error（token 非含有）。
    5. `APIURL` 未設定時はデフォルト `https://slack.com/api/chat.postMessage` を使う（実際にはモックへ向けず、デフォルト定数の値比較でよい）。

#### [NEW] `shared/libs/go/slacknotify/client.go`

*   **Technical Design**:
    ```go
    package slacknotify

    const defaultPostMessageURL = "https://slack.com/api/chat.postMessage"

    type Client struct {
        Token      string       // never log
        HTTPClient *http.Client // nil → http.DefaultClient
        APIURL     string       // empty → defaultPostMessageURL（統合テスト用に差し替え可）
    }

    // PostMessage posts text to channel. threadTS empty = new parent message.
    // Returns the message ts from Slack.
    func (c *Client) PostMessage(ctx context.Context, channel, text, threadTS string) (ts string, err error)
    ```
*   **Logic**:
    1. `HTTPClient` / `APIURL` のデフォルトを埋める。
    2. JSON body: `channel`, `text`；`threadTS != ""` のときだけ `thread_ts`。
    3. `Authorization: Bearer ` + token（ログに出さない）。
    4. 応答 JSON: `ok` が false または `ts` 空なら error。error 生成時は token を `%w`/`%s` に載せない（必要なら `channel` と Slack `error` コードのみ）。

---

### 3. ThreadStore（永続化）

#### [NEW] `shared/libs/go/slacknotify/store_test.go`

*   **ケース**:
    1. 欠落ファイル → `Get` は ok=false、エラーなし。
    2. `Put` 後 `Get(workDir, sessionID)` で `Channel`/`ThreadTS` 一致。
    3. 別 `(work_dir, session_id)` は独立。
    4. 同じキーへ再 `Put` は上書き。
    5. `Put` 後に **新しい Store インスタンス**（同じ path）で `Get` できる（再起動相当）。
    6. 原子書き込み: 書き込み後ファイルが YAML としてパース可能（temp+rename 方針は push store と同様）。

#### [NEW] `shared/libs/go/slacknotify/store.go`

*   **Technical Design（データ構造・仕様継承）**:
    ```go
    type ThreadRecord struct {
        WorkDir   string `yaml:"work_dir"`
        SessionID string `yaml:"session_id"`
        Channel   string `yaml:"channel"`
        ThreadTS  string `yaml:"thread_ts"`
    }

    type fileData struct {
        Threads []ThreadRecord `yaml:"threads"`
    }

    type Store struct {
        mu   sync.Mutex
        path string
    }

    func NewStore(path string) *Store
    func (s *Store) Get(workDir, sessionID string) (ThreadRecord, bool, error)
    func (s *Store) Put(rec ThreadRecord) error
    ```
*   **Logic**:
    *   キー一致は `WorkDir` と `SessionID` の両方が等しいこと。
    *   `loadLocked` / `saveLocked` は `features/web/internal/push.Store` と同型（`MkdirAll` → temp → write → `Rename`）。
    *   欠落ファイルは空スライス。

---

### 4. Slack Notifier（スレッド作成＋ターンコメント）

#### [NEW] `shared/libs/go/slacknotify/notifier_test.go`

*   **Description**: 仕様検証シナリオ 2〜6 を単体で固定。モックは差し替え可能な `PostMessageFunc` または `httptest` + `Client.APIURL`。
*   **ケース**:
    1. **初回 `turn_completed`**: PostMessage が 2 回（親→返信）。親に `thread_ts` 無し、返信に親の `ts`。Store に `thread_ts` 保存。親テキストに `session_id` と `work_dir` とディープリンク断片（`work_dir=` / `session=`）を含む。
    2. **同一セッション 2 回目**: PostMessage 1 回のみ（返信）。親は増えない。
    3. **再読込後継続**: Store をディスク経由で再 open し、返信のみ。
    4. **`turn_failed`**: 返信テキストに `Event.Title()`（`Turn failed`）または `Body()` 由来で失敗が分かる。
    5. **API エラー時**: 戻り error に token 文字列が含まれない（故意に token=`super-secret-token`）。
    6. **空 SessionID**: error（または no-op）。空セッションで親を乱立させない。実装は **error を返す**で固定。

#### [NEW] `shared/libs/go/slacknotify/notifier.go`

*   **Technical Design**:
    ```go
    type Notifier struct {
        Client  *Client
        Store   *Store
        Channel string // プロセス全体で単一（REQ-S4）
        createMu sync.Mutex // 同一セッションの二重親投稿防止（double-check）
    }

    func (n *Notifier) Notify(ctx context.Context, ev notify.Event) error
    ```
*   **Logic（Notify）**:
    1. `n` / `Client` / `Store` / `Channel` 無効、または `ev.SessionID == ""` → 適切な error または早期 return（空 SessionID は error）。
    2. `threadTS, err := n.ensureThread(ctx, ev)`:
       - `Store.Get` で見つかればその `ThreadTS`。
       - 無ければ `createMu` ロック → 再 Get → まだ無ければ親投稿:
         - 親 text（確定フォーマット）:
           ```
           Session <session_id>
           work_dir: <work_dir>
           <deeplink>
           ```
           `deeplink`: `work_dir` 空なら `/`；それ以外は `/?` + `url.Values` で `work_dir` と（非空なら）`session`（`push.DeepLinkURL` と同契約。shared に複製し feature import しない）。
       - 応答 `ts` を `Store.Put(ThreadRecord{WorkDir, SessionID, Channel, ThreadTS})`。
    3. 返信 text: `ev.Title() + "\n" + ev.Body()`。
    4. `Client.PostMessage(ctx, Channel, replyText, threadTS)`。
    5. 親成功・返信失敗時は Store に親が残っていてよい（次回は返信のみリトライ）。

---

### 5. web 設定

#### [MODIFY] `features/web/internal/config/config_test.go`（先）

*   **ケース**:
    1. Slack キー省略時デフォルト: `SlackBotTokenEnv == "PAB_SLACK_BOT_TOKEN"`、`SlackThreadsPath == "settings/slack_threads.yaml"`、`SlackChannelID == ""`、`SlackAPIURL == ""`。
    2. YAML で上書きできる。
    3. 未知フィールドは既存どおり `KnownFields` で拒否。

#### [MODIFY] `features/web/internal/config/config.go`

```go
type Config struct {
    // ...既存フィールド...
    SlackBotTokenEnv string `yaml:"slack_bot_token_env"`
    SlackChannelID   string `yaml:"slack_channel_id"`
    SlackThreadsPath string `yaml:"slack_threads_path"`
    SlackAPIURL      string `yaml:"slack_api_url"` // 空=本番 URL。統合テストのモック差し替え専用
}
```

*   **Logic（Load デフォルト）**:
    *   `SlackBotTokenEnv` 空 → `"PAB_SLACK_BOT_TOKEN"`
    *   `SlackThreadsPath` 空 → `"settings/slack_threads.yaml"`
    *   `SlackChannelID` / `SlackAPIURL` は空のまま（チャネル空＝Slack 無効）
    *   `validate` に Slack 必須チェックは追加しない（未設定で起動可）。

#### [MODIFY] `settings/web.yaml`

```yaml
# Slack outbound（全セッション共通の単一チャネル）。未設定またはトークン空で無効。
slack_bot_token_env: "PAB_SLACK_BOT_TOKEN"
slack_channel_id: ""   # 例: "C0123456789"
slack_threads_path: "settings/slack_threads.yaml"
# slack_api_url: ""    # 通常は省略（本番 Slack API）
```

#### [MODIFY] `.gitignore`

*   `settings/slack_threads.yaml` を追加（`push_subscriptions.yaml` の隣）。

---

### 6. `bin/web` 配線

#### [MODIFY] `features/web/main.go`

*   **Logic（notifier 組み立てを置き換え）**:
    ```go
    var parts notify.FanOut
    if pushEnabled {
        parts = append(parts, push.NewWebPushNotifier(...))
        log.Printf("web push enabled")
    } else {
        log.Printf("web push disabled (VAPID keys not set)")
    }

    slackToken := strings.TrimSpace(os.Getenv(cfg.SlackBotTokenEnv))
    slackChannel := strings.TrimSpace(cfg.SlackChannelID)
    slackEnabled := slackToken != "" && slackChannel != ""
    if slackEnabled {
        sc := &slacknotify.Client{
            Token:  slackToken,
            APIURL: strings.TrimSpace(cfg.SlackAPIURL),
        }
        parts = append(parts, &slacknotify.Notifier{
            Client:  sc,
            Store:   slacknotify.NewStore(cfg.SlackThreadsPath),
            Channel: slackChannel,
        })
        log.Printf("slack notify enabled (channel=%s)", slackChannel)
    } else {
        log.Printf("slack notify disabled (token or channel_id not set)")
    }

    var notifier notify.Notifier = notify.NopNotifier{}
    switch len(parts) {
    case 0:
        // Nop
    case 1:
        notifier = parts[0]
    default:
        notifier = parts
    }
    ```
*   **制約**: トークンをログに出さない（channel_id のみ可）。

---

### 7. 統合テスト（web + モック Slack）

#### [NEW] `tests/integration/web/web_slack_notify_test.go`

*   **テストケース**:
    1. **`TestWebSlackNotify_DisabledWithoutToken`**: `slack_channel_id` ありでもトークン空 → 起動成功、ログに `slack notify disabled`、ターン完了後もモック Slack へ 0 ヒット（モック URL を `slack_api_url` に書いてもトークン空なら Client 非生成）。
    2. **`TestWebSlackNotify_SessionThreadAndReuse`**:
       - モック Slack: リクエスト JSON を記録し、常に `{"ok":true,"ts":"<monotonic>"}`。
       - `extraYAML`: `slack_channel_id`, `slack_threads_path`, `slack_api_url: <mock>/chat.postMessage`（Client は APIURL をそのまま POST）。
       - `extraEnv`: `PAB_SLACK_BOT_TOKEN=test-token`（VAPID は空で Push 無効でも可）。
       - セッション作成 → `drainMessageStream` 1 回 → モックに親+返信の 2 POST。親に `thread_ts` 無し、返信に親 ts。threads YAML に 1 レコード。
       - 同じセッションでもう一度 `drainMessageStream` → POST は +1（返信のみ）。親は増えない。
       - `stopWeb` → 同 threads path で再起動 → 3 回目の drain → 返信のみ（親なし）。

*   **ヘルパー**: 既存 `startWebWith` / `drainMessageStream` / `loggedInClient` / `startAgentd` を再利用。

#### [MODIFY]（必要なら）`tests/integration/repo/module_layout_test.go`

*   変更不要想定。依存方向テストが `shared` ← `features/web`（`slacknotify` import）を許容し、feature 間が無いことを再確認するだけ。新規アサーションは必須にしない。

---

## Step-by-Step Implementation Guide

1. [x] **【Red→Green】FanOut**: `fanout_test.go` → `fanout.go`。
2. [x] **【Red→Green】Client**: `client_test.go` → `client.go`。
3. [x] **【Red→Green】Store**: `store_test.go` → `store.go`。
4. [x] **【Red→Green】Notifier**: `notifier_test.go` → `notifier.go`。
5. [x] **【Red→Green】config**: `config_test.go` 拡張 → `config.go`。
6. [x] **gitignore / web.yaml**: Slack キー追記。
7. [x] **main 配線**: FanOut + Slack。
8. [x] **【Red→Green】統合**: `web_slack_notify_test.go`。
9. [x] **README**: Slack 節。
10. [x] **Verification Plan** 実行と総合判定記入。

---

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **Integration — module boundary**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo" --specify "TestRepoDependencyDirection|TestRepoModuleLayout"
   ```
   *   **Log Verification**: feature→feature import violation が 0 件。

3. **Integration — Slack notify + Push 回帰**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebSlackNotify|TestWebPush"
   ```
   *   **Log Verification**: `slack notify enabled` / `disabled` がケースどおり。モックへの POST 回数・`thread_ts` 有無がアサーションどおり。ログに Bot Token が無い。

4. **E2E / GUI**:
   *   **本計画では SPA・Playwright E2E は不要**（UI 変更なし。通知はサーバ側 outbound）。代わりに `tests/integration/web/web_slack_notify_test.go` が `bin/web` + 偽 agentd + モック Slack の経路を固定する。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序

| Step | 層 | 試験 |
| --- | --- | --- |
| 1 | C: Client / Store | `client_test.go`, `store_test.go` |
| 2 | B: Notifier / FanOut | `notifier_test.go`, `fanout_test.go` |
| 3 | A: web 配線 + 実バイナリ | `config_test.go`, `web_slack_notify_test.go` |

#### 仕様シナリオ対応

| 仕様シナリオ | 自動証拠 |
| --- | --- |
| 1 トークン未設定 | `TestWebSlackNotify_DisabledWithoutToken` + main ログ |
| 2 初回スレッド | `notifier_test` + `TestWebSlackNotify_SessionThreadAndReuse` |
| 3 2 ターン目再利用 | 同上 |
| 4 再起動継続 | Store 単体 + 統合の stop/start |
| 5 turn_failed | `notifier_test` |
| 6 トークン非ログ | `client_test` / `notifier_test` |

#### 観点チェックリスト（§8.3）

| # | 観点 | 本計画での扱い |
| --- | --- | --- |
| 1 | 正常系 | 初回親+返信、2 回目返信のみ |
| 2 | 異常系・境界 | API ok:false、空 SessionID、トークン/チャネル欠落 |
| 3 | 外部連携 | httptest モック Slack；統合は実 `bin/web` |
| 4 | データ一貫性 | threads YAML の Put/Get・再読込 |
| 5 | 状態遷移 | 未スレッド→作成済→再利用 |
| 6 | 設定反映 | env + channel_id + api_url 差し替え |
| 7 | 副作用 | 無効時 0 ヒット；token 非ログ；gitignore |

#### セルフレビュー（§8.4）

1. **網羅性**: Must REQ-S1〜S7 とシナリオ 1〜6 に自動証拠あり。SO1 は明示的に対象外。
2. **証拠の十分性**: POST 回数・`thread_ts` 有無・YAML 内容・Title/Body を値で検証（「エラーなし」だけにしない）。
3. **迂回排除**: 統合は `slack_api_url` をモックに向け、Authorization と body を記録して本番 URL へ行かないことを確認。
4. **依存関係**: Client/Store → Notifier → FanOut/main → 統合の順。

**判定**: 上記がグリーンなら「セッションスレッド Slack 通知が動作している」と言い切れる。実 Slack Workspace への手動投稿は総合判定の任意補助とし、必須証拠にしない。

### 総合判定プロセス（testing-rules §9）

Verification の全コマンドが exit 0 のあと、§9.2 の 7 項目を確認し、下記テンプレートを埋める。

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- Build (`./scripts/process/build.sh`): PASS（Go 単体 + frontend Vitest 65 + 各 feature ビルド）
- Integration repo (`TestRepoDependencyDirection|TestRepoModuleLayout`): PASS（2）
- Integration web (`TestWebSlackNotify|TestWebPush`): PASS（4: Push 2 + Slack 2）
- 失敗 / 事実上スキップ: 0

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | SKIP なし |
| 2 | 部分的なエラー | ✅ | Slack/Push ログに panic・token 漏洩なし |
| 3 | 迂回処理による偽成功 | ✅ | 統合は `slack_api_url` をモックへ向け POST body/`thread_ts` を検証 |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | enabled/disabled ログとヒット数で確認 |
| 5 | テスト間の依存・順序問題 | ✅ | 一時ディレクトリ・独立モック |
| 6 | カバレッジの妥当性 | ✅ | REQ-S1〜S7・シナリオ 1〜6 に単体/統合証拠 |
| 7 | 外部システムの状態 | ✅ | 実 Slack 不使用（httptest モック）。本番 Workspace 手動疎通は任意 |

#### 判定理由
自動証拠（FanOut/Client/Store/Notifier 単体 + `bin/web` 統合）でセッションスレッド作成・再利用・無効時スキップ・再起動継続が確認できた。実 Slack への手動投稿は必須証拠にしていない（計画どおり）。

---

## Documentation

#### [MODIFY] `README.md`
*   **更新内容**: 「Slack 通知（セッションスレッド）」節を追加。
    *   Bot Token（`PAB_SLACK_BOT_TOKEN`）と `settings/web.yaml` の `slack_channel_id`。
    *   スコープ `chat:write`、チャネルへ Bot 招待。
    *   スレッドマップは `settings/slack_threads.yaml`（gitignore）。
    *   未設定時は無効のまま起動可能。

#### [MODIFY] `settings/web.yaml`
*   上記 Slack キー（空の `slack_channel_id` 付きサンプル）。

`prompts/specifications` はリポジトリに存在しないため更新対象なし。仕様書 [003-SlackSessionThreadNotify.md](../ideas/003-SlackSessionThreadNotify.md) の要件変更は本計画では不要（実装完了後に必要なら別コミット）。
