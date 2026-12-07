# 000: README 導入前提・手順の充実

> **対象文書**: リポジトリ直下 [README.md](../../../../../../README.md)  
> **関連仕様（既存節の正本の一部）**:  
> - [feat-push-notification/ideas/005-DeviceWebPushSetup.md](../../feat-push-notification/ideas/005-DeviceWebPushSetup.md)（Web Push 手順）  
> - [feat-skill-close/ideas/003-SlackSessionThreadNotify.md](../../feat-skill-close/ideas/003-SlackSessionThreadNotify.md)（Slack 通知）  
> - [feat-core/ideas/000-ModuleAndDirectoryArchitecture.md](../../feat-core/ideas/000-ModuleAndDirectoryArchitecture.md)（モジュール構成・利用モデル）  
> - [feat-core/ideas/002-WorkspaceRegistry.md](../../feat-core/ideas/002-WorkspaceRegistry.md)（ワークスペース登録）  
> - セキュリティ境界（far-knowledge）: Tailscale 隔離 + 共有トークン + `agentd` loopback のみ

## 1. 背景 (Background)

現状の `README.md` は製品の一行紹介の直後に、**Slack 通知**と **Web Push（デバイス手順）** だけが詳述されている。一方で、初めてホストに載せるときに必要な次の情報が欠けている。

- 何を前提ツールとして用意するか（Go / Node / Cursor CLI / Tailscale など）
- `bin/agentd` と `bin/web` をどうビルドするか
- `settings/*.yaml` と必須環境変数（特に `PAB_WEB_TOKEN`）をどう用意するか
- 起動順序・再起動・疎通確認（`healthz` / ログイン）
- ワークスペース登録と、エージェント実行までの最短パス

加えて、本ブリッジは **エージェント実行・ワークスペース操作・共有トークン認証** を扱うため、インターネットへ直接公開するとセキュリティ上の懸念が大きい。実装・運用は当初から **Tailscale（同一 tailnet）による隔離** を前提としており、共有トークン認証はその上での簡易ガードである。現状 README ではこの設計前提が冒頭で明示されておらず、公開デプロイ可能な一般 Web アプリと誤読されうる。

結果として、既存の Slack / Push 節は「動いている人向けの拡張手順」としては有用だが、**導入の入口**と **セキュリティ前提** が足りない。本仕様は README を「初めて動かすための手順書」に再構成し、Tailscale 前提を明記したうえで、既存の通知節は任意（オプション）節として残すことを要件化する。

コード本体の挙動変更は本仕様の対象外とする（文書と、文書を固定する自動検証が主眼）。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-R1: 冒頭に概要・構成・セキュリティ前提を置く**
  - README 先頭付近に、次を簡潔に記載すること。
    - 本リポジトリの目的（ローカル AI コーディング CLI とモバイル Web / 通知をつなぐブリッジ）
    - 主要プロセス: `bin/agentd`（Cursor アダプタ付き CAWA / arctic-tern）と `bin/web`（SPA・共有トークン認証・agentd への ReverseProxy）
    - 利用モデルの要点: ホスト上で稼働し、登録済みワークスペースを切り替えて対象プロジェクトを操作する（詳細は既存アーキテクチャ仕様へのリンクでよい）
  - **セキュリティ前提（必須・目立つ位置）**:
    - 本プロジェクトは **Tailscale（同一 tailnet）によるネットワーク隔離を前提に設計・開発した** こと。
    - インターネットへの直接公開（ポート開放、Funnel、一般向けクラウド公開など）は **想定外** であり、公開するとセキュリティ懸念が大きいこと。
    - 認証は共有トークン程度の簡易ガードであり、**Tailscale の代わりにはならない** こと。
    - `agentd` は loopback 既定で、外からは `web` 経由のみ到達する想定であること。

- **REQ-R2: 導入前提（Prerequisites）節を設ける**
  - 少なくとも次を列挙すること（バージョンはリポジトリの実体に合わせる）。
    - **Go**: `go.mod` の `go` ディレクティブ（現状 `1.27.0`）以上
    - **Node.js + npm**: フロントエンド（`features/web/web/`）のビルドに必要。メジャー版の目安を書く（例: 現行開発ホストで動いている版を参考値として記載）
    - **Cursor Headless CLI（`agent`）**: PATH 上で実行可能であること（`agent --version` で確認できること）
    - **Tailscale（必須前提）**: ホストとクライアント端末が同一 tailnet に参加すること。リモート／モバイル利用の正規経路。Push を使う場合は Serve HTTPS が別途必要（詳細は既存 Push 節へ誘導）
  - Tailscale を「あると便利」ではなく **セキュリティ境界の前提** として書くこと（REQ-R1 と矛盾させない）。
  - 任意前提として次を区別して書くこと。
    - Slack Bot Token（Slack 通知を使う場合）
    - VAPID 鍵（Web Push を使う場合）

- **REQ-R3: ビルド手順を記載する**
  - リポジトリ root で `scripts/process/build.sh` を実行し、`bin/agentd` と `bin/web` が生成されること、を手順として書くこと。
  - フロントを飛ばす開発用オプション `--skip-frontend` がある場合は「本番導入では使わない／初回導入ではフルビルド」と注記すること。

- **REQ-R4: 設定と秘密情報の手順を記載する**
  - 次の設定ファイルの役割を README に書くこと。
    - `settings/agentd.yaml` — agentd / arctic-tern 設定
    - `settings/web.yaml` — listen・`agentd_url`・認証 env 名・workspaces / push / slack パス
    - `settings/workspaces.yaml` — 登録ワークスペース一覧（`name` + 絶対 `path`）
  - **必須環境変数** `PAB_WEB_TOKEN`（`settings/web.yaml` の `auth_token_env`）を設定してから `bin/web` を起動すること、を明記すること。トークンは git に入れないこと。
  - ローカル上書き用に `tmp/agentd.yaml` / `tmp/web.yaml` を置ける場合は、`scripts/utils/restart_root_apps.sh` の優先ルールに合わせて書くこと。
  - 秘密・ランタイムデータ（トークン、VAPID 秘密鍵、`settings/push_subscriptions.yaml`、`settings/slack_threads.yaml` 等）をコミットしない旨を書くこと。

- **REQ-R5: 起動・停止・疎通の最短手順を記載する**
  - 推奨: `./scripts/utils/restart_root_apps.sh`（`--dry-run` 可）で root の agentd / web を止め直す手順を正とする。
  - 手動起動する場合の順序: **agentd → web**（既定 listen は agentd `127.0.0.1:8787`、web `127.0.0.1:8080`）。
  - 疎通確認として少なくとも次を含めること。
    1. `curl -sS http://127.0.0.1:8080/healthz`（または Tailscale Serve 後の HTTPS 同等）
    2. 共有トークンでの Web UI ログイン
  - ログ／PID の既定場所（`tmp/agentd.log` / `tmp/web.log`、`tmp/agentd.pid` / `tmp/web.pid`）を書くこと。

- **REQ-R6: ワークスペース登録と初回対話までの流れを記載する**
  - `settings/workspaces.yaml` を事前編集するか、ログイン後の Web UI から登録する、のいずれかを手順に含めること。
  - 登録後にワークスペースを選択し、セッションを開始して短いターンを送れること、までを「導入完了」の目安として書くこと。
  - `path` はホスト上の既存ディレクトリの絶対パスであること（clone 自動化はしない）を明記すること。

- **REQ-R7: 既存の Slack / Web Push 節を残し、任意節として再配置する**
  - 現行 README の Slack 節・Web Push（サーバ／iOS／Android）の内容は削除せず、**オプション機能**として概要・導入手順の後に置くこと。
  - 各節の先頭で「導入の必須手順ではない」と分かるようにすること。
  - Push 正規 URL（Tailscale Serve MagicDNS HTTPS）など、既存仕様で決着済みの内容は維持すること。

- **REQ-R8: 関連リンクとポータブルなパス表記**
  - 関連する既存仕様への Markdown 相対リンクを README 末尾または各節に残すこと。
  - ファイル参照はワークスペース相対パスとし、`file://` や環境依存の絶対パスを本文に書かないこと（`portable-file-references` 規約）。

- **REQ-R9: README 必須見出し・文言の自動固定**
  - 導入に必要な見出し（または同等の固定文字列）が `README.md` に存在することを、リポジトリ統合テスト（`tests/integration/repo/`）で検証すること。
  - 固定対象の例（実装時に最終リストを確定してよい。意味が同じなら文言微調整可）:
    - Tailscale（セキュリティ前提の明示に使う語）
    - 導入前提 / Prerequisites
    - ビルド
    - 設定
    - 起動
    - ワークスペース
    - （既存）Slack / Web Push 関連見出し
  - Tailscale 前提については、見出しだけでなく「公開は想定外／セキュリティ懸念」に相当する文言が本文に含まれることもテストで固定してよい。

### 2.2 任意要件 (Nice to Have)

- **REQ-RO1: `settings/example/` のサンプル設定**
  - コミット可能な例示 YAML（トークン無し）を `settings/example/` に置き、README からコピー手順で誘導してもよい。
- **REQ-RO2: トラブルシュート節**
  - よくある失敗（トークン未設定、`agent` が PATH に無い、agentd 未起動で proxy エラー、平文 HTTP で Push 不可）を短く列挙してもよい。
- **REQ-RO3: アーキテクチャ図**
  - Mermaid または ASCII で「Device → Tailscale → web → agentd → Cursor CLI」を示してもよい。

### 2.3 制約・対象外

- `bin/agentd` / `bin/web` の API・認証実装・設定スキーマの変更は対象外（文書が現行実装に追従する）。
- Playwright 等のブラウザ E2E 基盤の導入は対象外。
- **インターネット公開・Funnel・一般向けクラウド公開の手順は書かない**（単一ホスト＋ Tailscale の個人利用が正。公開を勧める文言を入れない）。
- Slack / Push の製品仕様変更は対象外（既存節の再配置と導入導線のみ）。
- Tailscale 以外の VPN / ゼロトラスト製品への一般化手順は対象外（必要なら後続仕様）。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart TB
  subgraph readme [README.md 構成]
    A[概要と構成]
    S[セキュリティ前提: Tailscale]
    B[導入前提]
    C[ビルド]
    D[設定と秘密情報]
    E[起動・疎通]
    F[ワークスペースと初回対話]
    G[オプション: Slack]
    H[オプション: Web Push]
    I[関連リンク]
  end
  A --> S --> B --> C --> D --> E --> F --> G --> H --> I
```

1. **文書編集のみを主作業とする**  
   `README.md` を REQ-R1〜R8 の順序で再構成する。既存 Slack / Push の本文は可能な限り移設し、重複する「一行紹介」だけを整理する。

2. **現行実装を正本とする**  
   起動フラグ・設定キー・スクリプト挙動は次を参照して記述する（推測で新手順を発明しない）。
   - `features/agentd/main.go`（`-config` / `-listen`）
   - `settings/web.yaml` / `settings/agentd.yaml`
   - `scripts/process/build.sh`
   - `scripts/utils/restart_root_apps.sh`

3. **自動検証**  
   `tests/integration/repo/` に README 見出し固定テストを追加する（例: `readme_onboarding_test.go`）。カテゴリは既存どおり `repo`。

4. **サンプル設定（任意）**  
   REQ-RO1 を採る場合は、秘密を含まない例だけを `settings/example/` に置き、実ファイル `settings/*.yaml` はホスト固有のままとする。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **セキュリティ前提が一読で分かる**
   1. README 冒頭付近で、Tailscale 前提で設計・開発したことと、インターネット直接公開は想定外であることが読める。
   2. 共有トークンだけでは公開境界にならないことが書いてある。
2. **文書だけで最短導入が追える**
   1. 前提ツール一覧（Tailscale を含む）を README だけで把握できる。
   2. ビルド → トークン設定 → `restart_root_apps.sh`（または手動起動）→ `healthz` → ログイン、の順が番号付きで追える。
3. **ワークスペースまで到達できる**
   1. README に従い `workspaces.yaml` または UI から 1 件登録する。
   2. 選択して短いターンを送れる、と完了条件が書いてある。
4. **オプション節の分離**
   1. Slack / Web Push 節が「任意」と分かる位置・文言になっている。
   2. 既存の iOS / Android Push 手順と Serve HTTPS の決着内容が残っている。
5. **秘密の扱い**
   1. README がトークン・VAPID 秘密鍵をリポジトリに入れないと明示している。
6. **自動固定**
   1. 必須見出し／Tailscale 前提の固定文言を欠いた README だと `repo` 統合テストが失敗する。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-R1〜R8 | 文書レビュー（構成・手順の欠落なし） |
| REQ-R9 | `tests/integration/repo` の README 見出し固定テスト |
| ビルド非破壊 | 下記 `build.sh`（文書＋テスト追加のみ想定） |
| 既存 Slack / Push 回帰（コード非変更時は任意） | 変更が文書のみなら必須としない。Go/フロントを触った場合のみ該当カテゴリを追加 |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. README 見出し固定（repo カテゴリ）:
   `scripts/process/integration_test.sh --categories "repo" --specify "ReadmeOnboarding|README"`

3. （任意）モジュール境界の回帰:
   `scripts/process/integration_test.sh --categories "repo" --specify "RepoModuleLayout"`

※ 本仕様は文書中心のため、`web` / `agentd` / `gui` / `e2e` カテゴリの追加実行は **コード変更が無い限り必須としない**。Nightly 全カテゴリ一括は不要。

---

## 6. 仮の決定・確認事項

- **決定（本仕様で固定）**: 導入の正ルートは「単一 Linux ホスト + Tailscale + 共有トークン」。インターネット直接公開・Funnel・一般向けクラウド公開は想定外であり、README でその旨を明記する（既存 Push 仕様の Serve／非 Funnel 境界と整合）。
- **仮の決定**: Node の必須バージョンは `package.json` に `engines` が無いため、README では「現行開発で確認済みのメジャー版を参考値として記載し、厳密 pin はしない」。将来 `engines` を入れたら README を追従する。
- **確認事項（運営者）**: 外部公開用に英語 README や CONTRIBUTING を分けるか。本仕様では **日本語の単一 README を充実させる** ことのみを必須とする。 — `backlog:7ef2f2d8-c063-4213-b9ce-52de83bb8f28`
