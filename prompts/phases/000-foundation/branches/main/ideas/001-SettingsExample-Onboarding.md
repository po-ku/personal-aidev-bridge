# 001: 導入用 settings/example とトラブルシュート

> **前提仕様（検証済み）**: [000-README-Onboarding.md](000-README-Onboarding.md)（実装・`TestReadmeOnboarding` グリーン）  
> **関連**: [000-ModuleAndDirectoryArchitecture.md](../../feat-core/ideas/000-ModuleAndDirectoryArchitecture.md)（`settings/example/` 配置の初期方針）、[002-WorkspaceRegistry.md](../../feat-core/ideas/002-WorkspaceRegistry.md)（欠落時は空一覧）  
> **先送りの取り込み**: 000 の REQ-RO1（サンプル設定）・REQ-RO2（トラブルシュート）。REQ-RO3（構成図）は本仕様でも対象外。  
> **確かめた根拠（平文）**: 計画 `000-README-Onboarding.md`、コミット `b565924`、ローカルで `build.sh` と `integration_test.sh --categories repo --specify ReadmeOnboarding|RepoModuleLayout` を再実行して PASS

## 0. 直前仕様の判定（Verify）

| 要件 | 判定 | 根拠 |
|------|------|------|
| REQ-R1 概要・Tailscale セキュリティ前提 | 満たしている | README 冒頭＋`## セキュリティ前提`。公開は想定外／トークンは代替にならない／loopback |
| REQ-R2 導入前提 | 満たしている | Go 1.27.0 / Node 24.x 参考 / agent / Tailscale 必須＋任意 Slack・VAPID |
| REQ-R3 ビルド | 満たしている | `scripts/process/build.sh` と `--skip-frontend` 注記 |
| REQ-R4 設定・秘密 | 満たしている | settings 役割、`PAB_WEB_TOKEN`、tmp 上書き、秘密非コミット |
| REQ-R5 起動・疎通 | 満たしている | `restart_root_apps.sh`、agentd→web、healthz、PID/ログ |
| REQ-R6 ワークスペース | 満たしている | yaml または UI、絶対パス、短いターンまで |
| REQ-R7 Slack/Push 任意節 | 満たしている | 「オプション機能」注記、本文・Serve 決着維持 |
| REQ-R8 相対リンク | 満たしている | `file://` なし。関連リンク節あり |
| REQ-R9 自動固定 | 満たしている | `tests/integration/repo/readme_onboarding_test.go` PASS（再実行確認） |
| REQ-RO1〜RO3 | 先送りのまま（問題ではない） | URR で先送り確定。本仕様で RO1/RO2 を Must に昇格 |

**総合**: 直しの仕様は不要。次は導入摩擦を減らす **サンプル設定とトラブルシュート**。

補足（本判定の対象外）: 作業ツリーに未コミットの `features/web` 差分（ワークスペース `os.Stat`、proxy `ErrorHandler`）があるが、000 の成果物ではなく本ワークフローでは触らない。次仕様にも混ぜない。

---

## 1. 背景 (Background)

000 で README は導入の入口になった。しかしクローン直後にコピーできる **秘密なしの設定見本** が無く、実ファイルは次の状態である。

- `settings/web.yaml` / `settings/agentd.yaml` は追跡済みだが、ホストごとの上書きやトークン env の置き方が README 文章だけに依存する。
- `settings/workspaces.yaml` は **HEAD に無く**、ローカル未追跡のホスト固有パスを持ちやすい（誤コミットや、新規クローンでの見本欠落）。
- 導入でよく詰まる点（トークン未設定、`agent` 不在、agentd 未起動、平文 HTTP で Push）は Push 節に散在し、必須導入パス上の短いトラブルシュートが無い。

000 が先送りした REQ-RO1 / RO2 を、導入ドキュメントの次スライスとして実装対象にする。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-E1: `settings/example/` にコミット可能な見本を置く**
  - 少なくとも次を追加すること（秘密・ホスト固有パスを含めない）。
    - `settings/example/agentd.yaml`
    - `settings/example/web.yaml`
    - `settings/example/workspaces.yaml`
  - `web.yaml` 見本は現行 `settings/web.yaml` のキー形に合わせ、`auth_token_env` は `PAB_WEB_TOKEN`、listen / agentd_url は loopback 既定、`slack_channel_id` は空、`vapid_subject` はプレースホルダでよい。
  - `workspaces.yaml` 見本は空一覧、またはプレースホルダ絶対パス（例: `/absolute/path/to/your/project`）を 1 件コメント付きで示し、実ホストパスを書かないこと。

- **REQ-E2: README からコピー手順を書く**
  - `## 設定`（または直下）に、example から `settings/` または `tmp/` へコピーする最短手順を追加すること。
  - 既存の `PAB_WEB_TOKEN`・秘密非コミットの注意と矛盾させないこと。
  - `TestReadmeOnboarding` の必須フレーズを壊さないこと。必要なら `settings/example` を mustContain に追加してよい。

- **REQ-E3: ホスト固有 workspaces の扱いを文書と ignore で固定する（仮）**
  - 仮の決定: `settings/workspaces.yaml` を `.gitignore` に追加し、コミット可能な正本見本は `settings/example/workspaces.yaml` のみとする。欠落時は既存どおり空一覧で起動できること。 — `backlog:b2e7665a-d15a-46e0-b799-ddc9646ade28`
  - README に「実ファイルはホスト固有なので example をコピーしてから path を直す」と書くこと。

- **REQ-E4: 導入向けトラブルシュート節を短く追加する**
  - README に `## トラブルシュート`（名称可）を設け、少なくとも次を列挙すること。
    1. `PAB_WEB_TOKEN` 未設定／短すぎ → web 起動失敗またはログイン不可
    2. `agent` が PATH に無い → ターン実行不可
    3. agentd 未起動 → web 経由 API が失敗（503 等）
    4. 平文 HTTP で Push しようとした → secure context 不足（詳細は Web Push 節へ誘導）
  - 必須導入の流れの直後（Slack/Push オプションより前、または関連リンクの直前）に置き、オプション機能と混同しないこと。
  - `TestReadmeOnboarding` にトラブルシュート見出し（または同等固定文字列）を追加すること。

### 2.2 任意要件 (Nice to Have)

- **REQ-EO1: VAPID 生成スクリプト化**
  - README のインライン `go run` を `scripts/utils/generate_vapid_env.sh` 等に切り出してもよい（000 REQ-PSO1 と同趣旨）。
- **REQ-EO2: `tmp/web.env.example`**
  - `PAB_WEB_TOKEN=...` だけの見本を `settings/example/` またはコメント付きで示してもよい（実トークンは書かない）。

### 2.3 制約・対象外

- `bin/agentd` / `bin/web` の認証・API・設定スキーマ変更は対象外（見本と文書・ignore・テスト固定のみ）。
- 000 の REQ-RO3（アーキテクチャ図）は対象外のまま。
- 英語 README / CONTRIBUTING 分割は対象外 — `backlog:7ef2f2d8-c063-4213-b9ce-52de83bb8f28`
- 未コミットの web 差分（ディレクトリ存在確認、proxy ErrorHandler）の製品化は本仕様の対象外（別途）。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart LR
  Ex["settings/example/*.yaml"] -->|"copy"| Local["settings/ or tmp/"]
  Local --> Web["bin/web"]
  Local --> Agentd["bin/agentd"]
  Readme["README 設定・トラブルシュート"] --> Ex
  Test["TestReadmeOnboarding"] -->|"pins"| Readme
```

1. **見本 YAML** を `settings/example/` に追加（秘密なし）。
2. **`.gitignore`** に `settings/workspaces.yaml` を追加（仮決定。覆すなら backlog を決着してから）。
3. **README** の設定節にコピー手順、トラブルシュート節を追加。Slack/Push はオプションのまま維持。
4. **`TestReadmeOnboarding`** を拡張し、`settings/example` とトラブルシュート見出しを固定。

---

## 4. 検証シナリオ (Verification Scenarios)

1. 新規クローン相当で `settings/example/` の 3 ファイルが読め、秘密・実ホストパスが無い。
2. README のコピー手順どおりに `settings/` または `tmp/` へ置き、`PAB_WEB_TOKEN` を載せて `restart_root_apps.sh` まで追える。
3. `settings/workspaces.yaml` が git 追跡対象外（ignore）であり、example 側だけが追跡される。
4. トラブルシュート節から、トークン／agent／agentd／Push+HTTP の典型原因に辿り着ける。
5. `TestReadmeOnboarding` が新見出し・`settings/example` 欠落で落ちる。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-E1 | example ファイルの存在と内容レビュー（秘密・実パス無し）。必要なら repo テストでパス存在を断言 |
| REQ-E2 / E4 | `TestReadmeOnboarding` の見出し・フレーズ拡張＋文書レビュー |
| REQ-E3 | `git check-ignore settings/workspaces.yaml` が ignore と判定。example は追跡対象 |
| ビルド非破壊 | 下記 |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. README／example 固定:
   `scripts/process/integration_test.sh --categories "repo" --specify "ReadmeOnboarding"`

3. （推奨）モジュール境界の保険:
   `scripts/process/integration_test.sh --categories "repo" --specify "RepoModuleLayout"`

※ アプリ本体を変えない限り `web` / `agentd` カテゴリの追加実行は必須としない。

---

## 6. 仮の決定・確認事項

- **仮の決定**: `settings/workspaces.yaml` は gitignore、見本は `settings/example/workspaces.yaml` のみ。 — `backlog:b2e7665a-d15a-46e0-b799-ddc9646ade28`
- **確認事項（継続）**: 英語 README / CONTRIBUTING 分割。 — `backlog:7ef2f2d8-c063-4213-b9ce-52de83bb8f28`
