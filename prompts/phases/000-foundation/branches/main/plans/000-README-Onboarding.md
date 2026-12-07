# 000-README-Onboarding

> **Source Specification**: [000-README-Onboarding.md](../ideas/000-README-Onboarding.md)

## Goal Description

リポジトリ直下 `README.md` を「初めてホストで動かすための導入手順書」に再構成する。冒頭で Tailscale によるネットワーク隔離をセキュリティ前提として明記し、ビルド／設定／起動／ワークスペースまでの最短手順を追加する。既存の Slack・Web Push 節は削除せずオプション節として後ろへ移す。文書内容は `tests/integration/repo` の見出し・文言固定テストで回帰防止する。アプリ本体の API・認証・設定スキーマは変更しない。

## User Review Required

1. **任意要件 REQ-RO1〜RO3**（`settings/example/`、トラブルシュート節、アーキテクチャ図）は本計画では **実装しない**（先送り）。必須の導入導線と Tailscale 明記を優先する。含める場合は指示してください。 → **確定: 先送り**
2. **Node バージョン表記**: `package.json` に `engines` が無いため、README には「参考: Node.js 24.x（開発ホスト確認値）」と書き、厳密 pin はしない（仕様の仮決定どおり）。 → **確定: Node.js 24.x 参考表記**

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-R1: 概要・構成・セキュリティ前提（Tailscale／非公開／トークンは代替にならない／agentd loopback） | Proposed Changes > `README.md` 節「概要」「セキュリティ前提」 |
| REQ-R2: Prerequisites（Go / Node / agent / Tailscale 必須、Slack・VAPID は任意） | Proposed Changes > `README.md` 節「導入前提」 |
| REQ-R3: `scripts/process/build.sh` と `--skip-frontend` 注記 | Proposed Changes > `README.md` 節「ビルド」 |
| REQ-R4: settings 役割、`PAB_WEB_TOKEN`、tmp 上書き、秘密をコミットしない | Proposed Changes > `README.md` 節「設定」 |
| REQ-R5: `restart_root_apps.sh`、手動起動順、healthz、ログ/PID | Proposed Changes > `README.md` 節「起動」 |
| REQ-R6: ワークスペース登録〜短いターンまで | Proposed Changes > `README.md` 節「ワークスペース」 |
| REQ-R7: 既存 Slack / Web Push を任意節として残す | Proposed Changes > `README.md`（現行本文を移設） |
| REQ-R8: 相対リンク、`file://` 禁止 | Proposed Changes > `README.md` 節「関連リンク」／全体 |
| REQ-R9: 見出し・Tailscale／非公開文言の自動固定 | Proposed Changes > `readme_onboarding_test.go` |
| REQ-RO1 / RO2 / RO3 | 本計画では先送り（User Review） |
| 制約: 公開手順を書かない、本体コード非変更、E2E 基盤非導入 | Verification Plan（E2E 不要理由）／Proposed Changes 範囲 |
| 検証シナリオ 1〜6 | Verification Plan + README 構成 + 固定テスト |
| 決定: 単一ホスト + Tailscale + 共有トークン | README セキュリティ前提節 |

## Proposed Changes

依存関係順・テスト先行（TDD）。`_test.go` を README 編集より先に記述・レッド確認する。

### 1. README 見出し・文言固定（repo 統合テスト）

#### [NEW] `tests/integration/repo/readme_onboarding_test.go`
*   **Description**: リポジトリ root の `README.md` が導入に必要な見出しと、Tailscale セキュリティ前提の固定文言を含むことを検証する。カテゴリは既存どおり `repo`（`tests/integration/repo`）。
*   **Technical Design**:
    ```go
    package repo

    import (
        "os"
        "path/filepath"
        "strings"
        "testing"
    )

    func TestReadmeOnboarding(t *testing.T) {
        root := repoRoot(t) // 既存 helper（module_layout_test.go）
        raw, err := os.ReadFile(filepath.Join(root, "README.md"))
        if err != nil {
            t.Fatalf("read README.md: %v", err)
        }
        body := string(raw)

        // 見出し（## 行に含まれること。文言は README 実装と一致させる）
        headings := []string{
            "## セキュリティ前提",
            "## 導入前提",
            "## ビルド",
            "## 設定",
            "## 起動",
            "## ワークスペース",
            "## Slack 通知",          // 既存節のタイトル先頭。移設後も維持
            "## Web Push 通知",       // 同上
        }
        for _, h := range headings {
            if !strings.Contains(body, h) {
                t.Errorf("README.md missing heading %q", h)
            }
        }

        // セキュリティ前提の本文固定（部分一致でよいが、意味が落ちない語を固定）
        mustContain := []string{
            "Tailscale",
            "同一 tailnet",
            "インターネット",
            "想定外",
            "セキュリティ懸念",
            "共有トークン",
            "代わりにはならない",
            "loopback",
            "PAB_WEB_TOKEN",
            "scripts/process/build.sh",
            "scripts/utils/restart_root_apps.sh",
            "healthz",
            "settings/workspaces.yaml",
        }
        for _, s := range mustContain {
            if !strings.Contains(body, s) {
                t.Errorf("README.md missing required phrase %q", s)
            }
        }

        // 公開を勧める文言の禁止（誤誘導防止）
        forbidden := []string{
            "Tailscale Funnel",
            "インターネットに公開する手順",
            "ポートを開放して公開",
        }
        for _, s := range forbidden {
            if strings.Contains(body, s) {
                t.Errorf("README.md must not contain public-exposure guidance %q", s)
            }
        }
    }
    ```
*   **Logic**:
    *   `repoRoot(t)` は既存 `module_layout_test.go` のものを再利用する（新規に同じ helper を複製しない）。
    *   見出し文字列は下記 README 構成の `## ...` と **完全一致**させる。見出し文言を変える場合はテスト側も同時更新する。
    *   「Funnel」単独禁止はしない（既存 Push 節に「Funnel によるインターネット公開はしない」があるため）。禁止リストは **公開手順を勧める句** に限定する。
    *   TDD: 本テスト追加直後は現行 README が見出し不足で **失敗（レッド）** する。その後 README を編集してグリーンにする。

### 2. README 再構成（文書）

#### [MODIFY] `README.md`
*   **Description**: 仕様 REQ-R1〜R8 の順で全面再構成する。現行の Slack 節・Web Push 節（サーバ／iOS／Android／関連コード）の本文は **削除せず**、オプション節として後半へ移設する。
*   **Technical Design（確定する見出しツリー）**:
    ```markdown
    # personal-aidev-bridge

    <一行概要>

    ## セキュリティ前提
    ## 導入前提
    ## ビルド
    ## 設定
    ## 起動
    ## ワークスペース
    ## Slack 通知（セッションスレッド）   # 既存。冒頭に「オプション」注記を追加
    ## Web Push 通知（デバイス向け）     # 既存。冒頭に「オプション」注記を追加
    ## 関連リンク
    ```
*   **Logic（各節に必ず書く内容。要約せず実装時にこの粒度で書く）**:

    **冒頭（概要）**
    *   目的: ローカルの AI コーディング CLI（Cursor CLI など）と、モバイル Web UI・Slack・Web Push 通知をつなぐ軽量ブリッジ。
    *   主要プロセス:
        *   `bin/agentd` — arctic-tern 組み込み、Cursor Headless アダプタ登録、既定 listen `127.0.0.1:8787`
        *   `bin/web` — React SPA 配信、共有トークン認証、`agentd` への ReverseProxy、既定 listen `127.0.0.1:8080`
    *   利用モデル: ホスト上で稼働し、登録済みワークスペース（絶対パス）を切り替えて対象プロジェクトを操作する。

    **## セキュリティ前提**（REQ-R1）
    *   本プロジェクトは **Tailscale（同一 tailnet）によるネットワーク隔離を前提に設計・開発した**。
    *   インターネットへの直接公開（ポート開放、Funnel、一般向けクラウド公開など）は **想定外** であり、公開すると **セキュリティ懸念が大きい**。
    *   Web の認証は **共有トークン** 程度の簡易ガードであり、**Tailscale の代わりにはならない**。
    *   `agentd` は **loopback** 既定。外からは `web` 経由のみ到達する想定。
    *   正規のリモート到達は同一 tailnet（必要に応じて Tailscale Serve の HTTPS。詳細は Web Push 節）。

    **## 導入前提**（REQ-R2）
    *   必須:
        *   Go `1.27.0` 以上（`go.mod` の `go` ディレクティブ）
        *   Node.js + npm（フロント `features/web/web/`）。参考: Node.js 24.x（開発ホスト確認値。`engines` 未 pin）
        *   Cursor Headless CLI（`agent`）が PATH 上にあること（`agent --version`）
        *   **Tailscale（必須）**: ホストとクライアントが同一 tailnet。セキュリティ境界の前提（「あると便利」ではない）
    *   任意:
        *   Slack Bot Token（`PAB_SLACK_BOT_TOKEN`）— Slack 節へ
        *   VAPID 鍵 — Web Push 節へ

    **## ビルド**（REQ-R3）
    *   リポジトリ root で:
        ```bash
        ./scripts/process/build.sh
        ```
    *   成功すると `bin/agentd` と `bin/web` が生成される。
    *   `--skip-frontend` は開発用。**初回導入・本番相当ではフルビルド**（フラグなし）を使う。

    **## 設定**（REQ-R4）
    *   `settings/agentd.yaml` — agentd / arctic-tern
    *   `settings/web.yaml` — `listen_addr` / `agentd_url` / `auth_token_env` / workspaces・push・slack パス
    *   `settings/workspaces.yaml` — `{ name, path }` 一覧（`path` は絶対パス）
    *   必須環境変数: `PAB_WEB_TOKEN`（`settings/web.yaml` の `auth_token_env`）。git に入れない。
    *   `restart_root_apps.sh` は `tmp/agentd.yaml` / `tmp/web.yaml` があればそれを優先し、無ければ `settings/` を使う。web 起動時は `tmp/vapid.env` / `tmp/web.env` があれば source する。
    *   秘密・ランタイム（トークン、VAPID 秘密鍵、`settings/push_subscriptions.yaml`、`settings/slack_threads.yaml`）はコミットしない。

    **## 起動**（REQ-R5）
    *   推奨:
        ```bash
        ./scripts/utils/restart_root_apps.sh --dry-run   # 確認
        ./scripts/utils/restart_root_apps.sh
        ```
    *   手動時の順序: **agentd → web**（既定 `127.0.0.1:8787` → `127.0.0.1:8080`）。
    *   疎通:
        1. `curl -sS http://127.0.0.1:8080/healthz`
        2. ブラウザで Web UI を開き、共有トークンでログイン
    *   PID/ログ: `tmp/agentd.pid` / `tmp/web.pid`、`tmp/agentd.log` / `tmp/web.log`

    **## ワークスペース**（REQ-R6）
    *   `settings/workspaces.yaml` を事前編集するか、ログイン後 UI から登録する。
    *   `path` はホスト上の **既存ディレクトリの絶対パス**（自動 clone はしない）。
    *   導入完了の目安: ワークスペース選択 → セッション開始 → 短いターン送信。

    **## Slack 通知… / ## Web Push 通知…**（REQ-R7）
    *   各節の直後（または見出し直下）に「**オプション機能**（導入の必須手順ではない）」と明記する。
    *   現行 README の手順本文・iOS/Android・Serve HTTPS 決着・仕様リンクは維持する。
    *   Push 節の「Funnel によるインターネット公開はしない」は残す（禁止リストの「公開手順」とは別で、否定文として許容）。

    **## 関連リンク**（REQ-R8）
    *   少なくとも次をワークスペース相対の Markdown リンクで列挙する（`file://` なし）:
        *   [000-README-Onboarding.md](prompts/phases/000-foundation/branches/main/ideas/000-README-Onboarding.md)
        *   [000-ModuleAndDirectoryArchitecture.md](prompts/phases/000-foundation/branches/feat-core/ideas/000-ModuleAndDirectoryArchitecture.md)
        *   [002-WorkspaceRegistry.md](prompts/phases/000-foundation/branches/feat-core/ideas/002-WorkspaceRegistry.md)
        *   [005-DeviceWebPushSetup.md](prompts/phases/000-foundation/branches/feat-push-notification/ideas/005-DeviceWebPushSetup.md)
        *   [003-SlackSessionThreadNotify.md](prompts/phases/000-foundation/branches/feat-skill-close/ideas/003-SlackSessionThreadNotify.md)
    *   ホスト固有の絶対パス（例: `/home/...`）や `file://` を新規に書かない。既存 Push 節の MagicDNS 例ホスト名は現行どおり残してよい。

## Step-by-Step Implementation Guide

1. **Red: README 固定テストを追加**
   *   Create `tests/integration/repo/readme_onboarding_test.go` with `TestReadmeOnboarding` as in Proposed Changes（headings / mustContain / forbidden）。
   *   Reuse `repoRoot` from `module_layout_test.go`（同パッケージ `repo`）。
2. **Red 確認**:
   *   Run `./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "repo" --specify "ReadmeOnboarding"`。
   *   Expect failure: 現行 README に `## セキュリティ前提` 等が無いこと。失敗理由が想定どおりなら次へ。
3. **Green: README を再構成**
   *   Edit `README.md` to the heading tree and section content in Proposed Changes。
   *   Move existing Slack and Web Push bodies under their headings; add「オプション機能」注記 at the top of each。
   *   Ensure every `mustContain` string appears; ensure no `forbidden` string appears。
4. **Green 確認**:
   *   Re-run the same build + integration command; `TestReadmeOnboarding` must pass。
5. **最終 Verification Plan を実行**（下記）。
6. **総合判定（testing-rules §9）** を実施し、計画書またはウォークスルーに記録する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **Integration Tests（README 固定）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo" --specify "ReadmeOnboarding"
   ```
   *   **Log Verification**: `TestReadmeOnboarding` PASS。見出し欠落や forbidden ヒットの `t.Errorf` が無いこと。

3. **Integration Tests（repo 回帰・任意だが推奨）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo" --specify "RepoModuleLayout"
   ```
   *   本計画はモジュール境界を変えないため保険。失敗したら無関係差分の混入を疑う。

4. **E2E Tests**:
   *   **本計画では追加しない。** 理由: GUI / API / ランタイム挙動の変更が無く、`tests/e2e/` の Playwright 基盤も未導入（仕様の制約どおり）。文書の自動証拠は `TestReadmeOnboarding`（repo 統合）とする。手動ブラウザ操作を主検証にしない。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序
1. **末端**: `README.md` 文字列の存在／禁止（`TestReadmeOnboarding`）— 文書成果物そのもの。
2. **上位のランタイム経路**: 本計画の対象外（agentd/web 非変更）。

#### 観点チェックリスト
| # | 観点 | 本計画での扱い |
|---|------|----------------|
| 1 | 正常系 | 必須見出し・必須フレーズが全て含まれる |
| 2 | 異常系・境界 | 公開誘導の forbidden 句が無い |
| 3 | 外部連携 | ファイルシステム上の実 `README.md` を読む（モックしない） |
| 4 | データ一貫性 | N/A（永続データ変更なし） |
| 5 | 状態遷移 | N/A |
| 6 | 設定・構成 | README が `settings/*`・env・スクリプトパスを実名で指すことをフレーズ固定 |
| 7 | 副作用 | テストは読取のみ。リポジトリを書き換えない |

#### セルフレビュー結果（§8.4）
1. **網羅性**: 仕様の必須節（セキュリティ〜ワークスペース＋既存通知見出し）と Tailscale／非公開／トークン限界の文言を固定すれば、REQ-R9 とシナリオ 1/6 の自動証拠になる。手順の「読みやすさ」自体は文書レビューだが、欠落はテストで落ちる。
2. **証拠の十分性**: 「ファイルが存在する」だけでなく、具体的見出しと必須フレーズ・禁止フレーズを断言する。
3. **迂回排除**: root の `README.md` を直接読む。別ドキュメントへの誘導だけではパスしない。
4. **依存関係**: 単一レイヤのため破綻なし。`RepoModuleLayout` は独立保険。

### 総合判定プロセス（testing-rules §9）

全自動テスト成功後、実装者は次を確認して判定を記録する。

| # | チェック項目 | 確認内容（本計画） |
|---|------------|-------------------|
| 1 | スキップ | `TestReadmeOnboarding` が Skip していない |
| 2 | 部分エラー | 統合ログに無関係な ERROR/panic が無い |
| 3 | 迂回 | 別 README や一時ファイルを読んでいない（root `README.md`） |
| 4 | コンフィグ誤適用 | N/A（アプリ設定非変更） |
| 5 | 順序依存 | `--specify "ReadmeOnboarding"` 単独で同結果 |
| 6 | カバレッジ | 新規テストが REQ-R9 をカバー。Slack/Push 本文移設後も見出しが残る |
| 7 | 外部状態 | git 作業ツリー上の README を読むだけ |

判定フォーマットは testing-rules §9.3 に従う（✅ / ⚠️ / ❌）。

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- `./scripts/process/build.sh` PASS
- `TestReadmeOnboarding` PASS（単独 specify）
- `TestRepoModuleLayout` PASS
- 事実上スキップ: 0

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | Skip なし |
| 2 | 部分的なエラー | ✅ | Readme/ModuleLayout に ERROR/panic なし |
| 3 | 迂回処理による偽成功 | ✅ | root `README.md` を直接読取 |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | N/A（文書＋固定テストのみ） |
| 5 | テスト間の依存・順序問題 | ✅ | `--specify ReadmeOnboarding` 単独で PASS |
| 6 | カバレッジの妥当性 | ✅ | REQ-R9 と必須見出し／Tailscale 文言を固定 |
| 7 | 外部システムの状態 | ✅ | ファイル読取のみ |

#### 判定理由
TDD でレッド（見出し欠落）→ README 再構成 → グリーンを確認済み。アプリ本体は未変更。E2E は計画どおり対象外。

## Documentation

`prompts/specifications/` は存在しないため更新対象なし。

#### [MODIFY] `README.md`
*   **更新内容**: 本計画の主成果物（導入前提・手順・セキュリティ前提の追加と既存通知節の再配置）。

#### （参照のみ・編集不要）仕様書
*   `prompts/phases/000-foundation/branches/main/ideas/000-README-Onboarding.md` — 本計画の Source。実装完了後も内容変更は必須としない。
