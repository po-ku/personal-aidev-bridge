# 001-SettingsExample-Onboarding

> **Source Specification**: [001-SettingsExample-Onboarding.md](../ideas/001-SettingsExample-Onboarding.md)

## Goal Description

導入用に秘密なしの `settings/example/`（agentd / web / workspaces）を追加し、README にコピー手順とトラブルシュート節を足す。ホスト固有の `settings/workspaces.yaml` を `.gitignore` し、`TestReadmeOnboarding` で見出し・example・ignore を固定する。アプリ本体の API／認証は変更しない。

## User Review Required

None.

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-E1: `settings/example/{agentd,web,workspaces}.yaml` | Proposed Changes > example YAML |
| REQ-E2: README コピー手順 | Proposed Changes > `README.md`（`## 設定`） |
| REQ-E3: workspaces.yaml gitignore + README 注記 | Proposed Changes > `.gitignore`、`README.md` |
| REQ-E4: トラブルシュート節 + テスト固定 | Proposed Changes > `README.md`、`readme_onboarding_test.go` |
| REQ-EO1 / EO2 | 本計画では実装しない |
| 制約: 本体コード非変更、RO3・英語分割・未コミット web 差分は対象外 | 変更範囲外 |
| 検証シナリオ 1〜5 | Verification Plan |
| 仮決定 workspaces gitignore | `.gitignore` + backlog `b2e7665a-d15a-46e0-b799-ddc9646ade28` |

## Proposed Changes

依存関係順・テスト先行（TDD）。`_test.go` を文書・example より先にレッド確認する。

### 1. README／example／ignore 固定（repo 統合テスト）

#### [MODIFY] `tests/integration/repo/readme_onboarding_test.go`
*   **Description**: 既存 `TestReadmeOnboarding` を拡張し、トラブルシュート見出し、`settings/example` 文言、example 3 ファイルの存在、`.gitignore` による `settings/workspaces.yaml` 除外を断言する。
*   **Technical Design**:
    ```go
    // Add to headings:
    "## トラブルシュート",

    // Add to mustContain:
    "settings/example",

    // After body checks:
    for _, rel := range []string{
        "settings/example/agentd.yaml",
        "settings/example/web.yaml",
        "settings/example/workspaces.yaml",
    } {
        if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
            t.Errorf("missing example file %s: %v", rel, err)
        }
    }

    ignoreRaw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
    if err != nil {
        t.Fatalf("read .gitignore: %v", err)
    }
    if !strings.Contains(string(ignoreRaw), "settings/workspaces.yaml") {
        t.Errorf(".gitignore must list settings/workspaces.yaml")
    }
    ```
*   **Logic**:
    *   既存 headings / mustContain / forbidden は維持する（000 回帰を壊さない）。
    *   TDD: 拡張直後は README・example・gitignore 未整備のためレッド。実装後グリーン。

### 2. 見本設定

#### [NEW] `settings/example/agentd.yaml`
*   **Description**: 現行 `settings/agentd.yaml` と同形の見本（秘密なし）。
*   **Logic（ファイル全文）**:
    ```yaml
    # Example agentd / arctic-tern config. Copy to settings/agentd.yaml or tmp/agentd.yaml.
    # Public API listen is set by bin/agentd -listen (default 127.0.0.1:8787).
    llm_gateway:
      port: 14000
      model_profiles_path: "settings/model_profiles.yaml"

    vault:
      backends: [env, keyring]

    agent_service:
      port: 3100

    log:
      level: "info"
      outputs:
        - type: "stdout"
    ```

#### [NEW] `settings/example/web.yaml`
*   **Description**: 現行 `settings/web.yaml` のキー形に合わせた見本。
*   **Logic（ファイル全文）**:
    ```yaml
    # Example web config. Copy to settings/web.yaml or tmp/web.yaml.
    # Set PAB_WEB_TOKEN in the environment before starting bin/web (do not commit tokens).
    listen_addr: "127.0.0.1:8080"
    agentd_url: "http://127.0.0.1:8787"
    auth_token_env: "PAB_WEB_TOKEN"
    workspaces_path: "settings/workspaces.yaml"
    push_subscriptions_path: "settings/push_subscriptions.yaml"
    vapid_public_key_env: "PAB_VAPID_PUBLIC_KEY"
    vapid_private_key_env: "PAB_VAPID_PRIVATE_KEY"
    # Contact for VAPID JWT "sub". Do NOT write "mailto:..." (webpush-go prepends it).
    vapid_subject: "pab-web-push@example.com"
    slack_bot_token_env: "PAB_SLACK_BOT_TOKEN"
    slack_channel_id: ""
    slack_threads_path: "settings/slack_threads.yaml"
    public_base_url: ""
    ```

#### [NEW] `settings/example/workspaces.yaml`
*   **Description**: 空一覧の見本。実ホストパスは書かない。
*   **Logic（ファイル全文）**:
    ```yaml
    # Example workspace list. Copy to settings/workspaces.yaml, then add name/path
    # with an absolute directory that exists on this host (or register via Web UI).
    # settings/workspaces.yaml is gitignored (host-specific).
    workspaces: []
    ```

### 3. gitignore

#### [MODIFY] `.gitignore`
*   **Description**: ホスト固有のワークスペース一覧を除外する。
*   **Logic**: `settings/slack_threads.yaml` の近くに次を追加する。
    ```
    # Host-specific workspace registry (use settings/example/workspaces.yaml as template)
    settings/workspaces.yaml
    ```

### 4. README

#### [MODIFY] `README.md`
*   **Description**: `## 設定` に example コピー手順と workspaces 注記を追加。`## ワークスペース` の直後（Slack の前）に `## トラブルシュート` を追加。
*   **Logic（追加する文面）**:

    **`## 設定` に追記**:
    *   見本からのコピー例:
        ```bash
        cp settings/example/agentd.yaml settings/agentd.yaml
        cp settings/example/web.yaml settings/web.yaml
        cp settings/example/workspaces.yaml settings/workspaces.yaml
        ```
      （上書きしたくない場合は `tmp/agentd.yaml` / `tmp/web.yaml` へコピーし、`restart_root_apps.sh` の優先ルールを使う、と書く。）
    *   `settings/workspaces.yaml` はホスト固有のため gitignore。example をコピーしてから `path` を実ディレクトリの絶対パスに直す（または UI から登録）。

    **`## トラブルシュート`（ワークスペース節の直後）**:
    1. `PAB_WEB_TOKEN` 未設定／短すぎ → web 起動失敗またはログイン不可
    2. `agent` が PATH に無い → ターン実行不可（`agent --version`）
    3. agentd 未起動 → web 経由 API が失敗（503 等）。`tmp/agentd.log` と `restart_root_apps.sh` を確認
    4. 平文 HTTP で Push → secure context 不足。Web Push 節の Serve HTTPS へ誘導

    *   既存の 000 必須フレーズ（Tailscale、同一 tailnet、想定外、セキュリティ懸念、代わりにはならない、loopback、PAB_WEB_TOKEN、build.sh、restart_root_apps.sh、healthz、settings/workspaces.yaml）を消さない。
    *   forbidden（`Tailscale Funnel`、公開手順を勧める句）を新規に入れない。

## Step-by-Step Implementation Guide

1. **Red**: `readme_onboarding_test.go` を Proposed Changes どおり拡張する。
2. **Red 確認**: `./scripts/process/build.sh --skip-frontend && ./scripts/process/integration_test.sh --categories "repo" --specify "ReadmeOnboarding"` が失敗することを確認（想定どおりの欠落）。
3. **Green**: `.gitignore`、`settings/example/*.yaml`、`README.md` を更新する。
4. **Green 確認**: 同コマンドで `TestReadmeOnboarding` PASS。
5. **最終 Verification Plan** を実行する。
6. **総合判定（testing-rules §9）** を計画書に記録する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **Integration Tests**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo" --specify "ReadmeOnboarding"
   ```
   *   **Log Verification**: `TestReadmeOnboarding` PASS。example 欠落・gitignore 欠落の Error 無し。

3. **Integration Tests（推奨）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo" --specify "RepoModuleLayout"
   ```

4. **E2E Tests**:
   *   **本計画では追加しない。** 理由: GUI/API 非変更。文書・設定見本・ignore の証拠は repo 統合テスト。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序
1. example ファイル存在 + `.gitignore` 行
2. README 見出し／フレーズ（既存 000 + 新規）

#### 観点チェックリスト
| # | 観点 | 本計画 |
|---|------|--------|
| 1 | 正常系 | example 3 ファイル・トラブルシュート見出し・`settings/example` |
| 2 | 異常系 | 公開誘導 forbidden 維持 |
| 3 | 外部連携 | 実ファイル／`.gitignore` 読取 |
| 4–5 | データ／状態 | N/A |
| 6 | 設定 | example キー形が現行 web/agentd に揃う（文書レビュー） |
| 7 | 副作用 | テストは読取のみ |

#### セルフレビュー結果（§8.4）
1. 網羅性: E1–E4 の自動証拠を example 存在・ignore・見出しでカバー。
2. 証拠の十分性: フレーズだけでなくファイル Stat と ignore 行を断言。
3. 迂回排除: root README / example / `.gitignore` を直接読む。
4. 依存: 単一レイヤ。

### 総合判定プロセス（testing-rules §9）

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- `./scripts/process/build.sh` PASS
- `TestReadmeOnboarding` PASS
- `TestRepoModuleLayout` PASS
- `git check-ignore settings/workspaces.yaml` → ignore

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップ | ✅ | なし |
| 2 | 部分エラー | ✅ | なし |
| 3 | 迂回 | ✅ | root README / example / `.gitignore` 直接読取 |
| 4 | コンフィグ誤適用 | ✅ | N/A |
| 5 | 順序依存 | ✅ | specify 単独 PASS |
| 6 | カバレッジ | ✅ | E1–E4 を固定 |
| 7 | 外部状態 | ✅ | ファイル読取のみ |

#### 判定理由
TDD レッド（見出し・example・gitignore 欠落）→ 実装 → グリーン。アプリ本体未変更。

## Documentation

#### [MODIFY] `README.md`
*   **更新内容**: 設定コピー手順、workspaces gitignore 注記、トラブルシュート節。

#### （参照のみ）
*   `prompts/phases/000-foundation/branches/main/ideas/001-SettingsExample-Onboarding.md`
