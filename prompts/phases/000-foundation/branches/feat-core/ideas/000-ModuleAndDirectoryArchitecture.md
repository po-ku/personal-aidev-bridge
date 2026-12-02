# 000: 全体モジュール構成およびディレクトリ設計

## 1. 背景 (Background)

`personal-aidev-bridge` は、ローカル環境で動作する AI コーディング CLI（特に Cursor Headless CLI）を、モバイル Web UI・Slack・Push 通知と非同期に接続する軽量ブリッジである。

エージェント実行基盤（セッション永続化、SSE ストリーミング・再接続フォロー、ターン割り込み、マルチモーダル入力、Usage 集計など）をゼロから自前実装すると保守コストが大きくなる。一方、`github.com/axsh/arctic-tern` は組み込み可能な軽量ランタイムとして CAWA（Coding Agent Web API）を提供しており、`shared/libs/go/codingagent` の公開インターフェースと `init()` レジストリ機構（`codingagent.Register`）によって、フォークせずに外部パッケージから新しいコーディングエージェント用アダプタを追加できる設計になっている。

そのため本プロジェクトでは、`github.com/axsh/arctic-tern` をエージェント実行基盤として取り込み、本リポジトリ側で **Cursor Headless CLI（`agent -p --output-format stream-json`）用アダプタ** を追加した上で、フロントエンド・通知ブリッジ層を構築する方針を採用する。

現在のリポジトリは初期スキャフォールド直後の状態であり、以下の課題がある。

- ルート `go.mod` および共有ライブラリ配置（`shared/libs/go/`）が未定義である。
- 既存の `features/web/go.mod` にスキャフォールド時の仮モジュールパス（`github.com/axsh/tokotachi/features/web`）が残っている。
- エージェント実行サーバと Web UI / 通知ブリッジを機能別に分離するディレクトリ・バイナリ構成が未確定である。
- `scripts/process/build.sh` がルート Go モジュールおよびフロントエンド（React + TypeScript + Vite）のビルド・単体テストに対応していない。

本仕様書は、後続の機能実装（Cursor アダプタ詳細、Web UI、Push 通知、Slack 連携）の土台として、全体のモジュール構成・ディレクトリ設計・依存方向ルール・ビルド／テスト基盤の骨格を定義する。

### 1.1 利用モデル（前提）

本リポジトリは **開発作業を行うための環境** である。稼働後は、この環境の Web UI から **対象プロジェクト** の開発作業を行う。

- 対象プロジェクトは複数あり、利用者は作業中に **切り替えながら** 操作する。
- 切替の単位は `agentd` の **ワークスペース**（エージェントが作業する作業ディレクトリの絶対パス）とする。
- ワークスペースごとにセッションを **完全分離** する。あるワークスペースのセッションは、別のワークスペースから参照・操作できない。
- 1 つの `agentd` プロセスが複数のワークスペースを扱う。ワークスペースごとにポートを分ける必要は無い。
- 切替だけでは、切替前のワークスペースのセッションは **残る**（再度切り替えると続きから再開できる）。
- セッションは利用者の操作で **破棄** できる。破棄した場合、そのセッションの記録は残さない。
- 対象プロジェクトの **登録方法**（設定ファイル、Web UI からの登録など）は未検討であり、`backlog:5ded9480-a52f-43b7-a0bf-aff566caa175` で先送りとする。本仕様では、登録済みのワークスペースが存在することを前提とする。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-M1: Go マルチモジュール構成（`arctic-tern` 同型）**
  - リポジトリルートにルートモジュール `github.com/po-ku/personal-aidev-bridge` の `go.mod` を配置し、`shared/libs/go/` 配下の共有パッケージを管理する。
  - 実行可能な各アプリケーションは `features/<name>/go.mod`（モジュールパス: `github.com/po-ku/personal-aidev-bridge/features/<name>`）として独立モジュール化し、ローカルのルートモジュールを `replace` で参照する。
  - 既存の `features/web/go.mod` の仮モジュールパスを `github.com/po-ku/personal-aidev-bridge/features/web` に是正する。
  - 統合テストは `tests/go.mod`（モジュールパス: `github.com/po-ku/personal-aidev-bridge/tests`）として独立モジュール化する。

- **REQ-M2: 機能別バイナリ分離（プロセス責務の分離）**
  - エージェント実行ランタイムと UI / 通知ブリッジを独立した feature バイナリとして分離する。
  - **`features/agentd`**: `github.com/axsh/arctic-tern/server` を組み込み起動し、`shared/libs/go/codingagent/cursor` をブランクインポートして Cursor Headless アダプタを CAWA に登録・公開するバイナリ（出力先: `bin/agentd`）。
  - **`features/web`**: モバイル向け Web UI の配信、`/api/` の転送（SSE を即時に流す）、簡易認証を担うバイナリ（出力先: `bin/web`）。`features/agentd` へは `httputil.ReverseProxy` で透過的に転送し、`github.com/axsh/arctic-tern/client/v1` には依存しない（決定事項。Plan Part3 の User Review 2）。Web Push 通知の購読・配信は本仕様の対象外（先送り）。

- **REQ-M3: 共有ライブラリ層と依存方向の厳格化**
  - 複数 feature で共有する Go パッケージはすべて `shared/libs/go/` 配下に配置する。
  - 依存方向は **`features/*` → `shared/libs/go/*` → 外部ライブラリ（`arctic-tern` 等）** の単方向のみ許可する。
  - `features/*` 同士の直接 import（例: `features/web` から `features/agentd` のパッケージを import すること）および `shared/libs/go/*` から `features/*` への逆依存を禁止する。

- **REQ-M4: Cursor Headless アダプタの配置とプラグイン登録境界**
  - Cursor Headless アダプタは `shared/libs/go/codingagent/cursor` に配置する。
  - `github.com/axsh/arctic-tern/shared/libs/go/codingagent` の `CodingAgent` および `Session` インターフェースを実装し、`init()` 内で `codingagent.Register("cursor", factory)` を呼び出す構成とする。
  - `features/agentd` は同パッケージをブランクインポート（`_ "github.com/po-ku/personal-aidev-bridge/shared/libs/go/codingagent/cursor"`）するだけでアダプタを有効化できること。
  - なお、Cursor CLI の `stream-json` 詳細プロトコル変換・権限モード詳細設計は後続仕様に委譲し、本仕様ではパッケージ境界と最小スケルトン／登録契約を確定する。

- **REQ-M5: モバイル Web UI（React + TypeScript + Vite）と Go `embed` 構成**
  - モバイル Web UI のフロントエンドソースは `features/web/web/` に配置する（React + TypeScript + Vite）。
  - フロントエンドのビルド成果物（`features/web/web/dist/` 等）を `features/web` 内の Go パッケージから `//go:embed` で埋め込み、実行時は単一の `bin/web` バイナリから SPA 静的アセットおよび PWA マニフェスト／Service Worker を配信できる構成とする。
  - ビルド成果物ディレクトリ（`dist/`）および `node_modules/` は `.gitignore` 対象とし、リポジトリにコミットしない（ソースのみ追跡し、ビルド時に生成する）。

- **REQ-M6: 設定ファイル・成果物・一時ファイルの配置規約**
  - 環境依存の設定やサンプル設定は `settings/` 配下の YAML ファイルで管理し、コード内にハードコードしない（例: `settings/example/agentd.yaml`, `settings/example/web.yaml`）。
  - ビルド済みバイナリは `bin/`、作業中の中間ファイル・ログ・PID 等は `tmp/` に出力し、いずれも `.gitignore` で除外する。

- **REQ-M7: 標準ビルド・テストスクリプトの統合対応**
  - `scripts/process/build.sh` が以下を一貫して実行できること。
    1. ルートモジュール（`shared/libs/go/...`）の単体テストおよびコンパイル検証。
    2. フロントエンド（`features/web/web/`）の単体テストおよび本番ビルド（Go `embed` 前提のため `features/web` の Go ビルドより先に実行する）。開発中の高速検証用に `--skip-frontend` オプションをサポートする。
    3. 各 feature（`features/*/go.mod`）の単体テストおよびバイナリビルド（`go build -o bin/<name> .`）。
  - `scripts/process/integration_test.sh` が `tests/go.mod` 配下の統合テストを実行でき、`--specify` および将来的なカテゴリ分離（`--categories`）で影響範囲を絞って実行できること。

- **REQ-W1: ワークスペースの切替**
  - `features/web` の Web UI は、現在のワークスペース（作業ディレクトリの絶対パス）を 1 つ保持し、切替できること。
  - 切替は `features/agentd` へのリクエストに対象ワークスペースを指定して行う（`arctic-tern` の一覧 API が `work_dir` を取ることに合わせる）。
  - 切替によって `agentd` プロセスは再起動しない。

- **REQ-W2: セッションの完全分離**
  - セッションは作成されたワークスペースに属する。一覧・再開・送信・割り込み・破棄のすべての操作は、そのセッションのワークスペースに対してのみ行える。
  - セッションの保存先は、ワークスペース直下の `.tern/<session_id>/`（`arctic-tern` の既定の保存規則）とする。`agentd` 間で保存先を共有しない。
  - ワークスペース A のセッション ID を、ワークスペース B の指定で操作した場合は拒否する（「見つからない」と同じ扱い）。

- **REQ-W3: セッションの継続**
  - ワークスペースを切り替えても、切替前のワークスペースのセッションは削除されない。
  - 切替先のワークスペースで一覧を開くと、そのワークスペースのセッションのみが表示される。

- **REQ-W4: セッションの破棄**
  - 利用者は、指定したセッションを破棄できる。
  - 破棄は、セッションの記録（`.tern/<session_id>/` 配下のファイル）を削除し、以後そのセッション ID では再開できないこと。
  - 注記: `arctic-tern` の `WorkspaceSessionStore.Delete` はメモリ上のキャッシュを消すだけでディスクのファイルは残る。そのため、破棄はディスク上の `.tern/<session_id>/` の削除まで行う必要がある。実装の担当（`agentd` 側のハンドラか、`features/web` 側か）は実装計画で決める。

- **REQ-W5: 対象ワークスペースの登録（未決）**
  - 登録方法は未決のため、本仕様では具体的な API や設定項目を定めない（`backlog:5ded9480-a52f-43b7-a0bf-aff566caa175`）。

### 2.2 任意要件 (Nice to Have / 将来拡張枠)

- **REQ-O1: Slack 連携 feature の拡張枠**
  - Slack Bot / Socket Mode / Events API 連携は `features/slack/` として独立バイナリ（`bin/slack`）を追加できる構成とし、通知イベント共通抽象（`shared/libs/go/notify`）を介して `features/web`（Web Push）と一貫した通知モデルを共有できるようにする。
- **REQ-O2: 起動オーケストレーション用ラッパースクリプト**
  - 開発時に `agentd` と `web` をまとめて起動・停止するための補助スクリプトを `scripts/dev/` 配下に追加できる余地を残す。

### 2.3 制約事項・仮決定

- **外部からの到達と認証（決定）**: 端末からの接続は **Tailscale によるネットワーク隔離** で行う。`features/web` は **簡易認証**（設定で与えた共有トークンによるログイン）で入口を守る。`features/agentd` の公開ポートは `127.0.0.1` のみに bind し、外部へ直接露出させない。認証方式の詳細は Plan Part3 に書く。
- **E2E（決定）**: E2E のディレクトリ `tests/e2e/` だけを用意する。E2E 基盤（Playwright、Docker）は導入しない。
- **生成物の追跡（決定）**: `tmp/` と `bin/` は `.gitignore` で除外し、既に追跡されていた `tmp/dist/` は追跡対象から外す（ファイルはディスクに残す）。
- **Cursor CLI の権限マッピング（Step 0 の採取で確定）**: `--sandbox enabled` は、サンドボックスが起動できないホスト（AppArmor による制限）で exit 1 になるため使わない。`read-only` は `--mode ask`（編集を拒否）、`workspace-write` は CLI の既定権限、`danger-full-access` は `--force` に写す。採取の結果は Plan Part1 の Step 0 に記録する。
- **テストの配置（差分の理由）**: 5.1 の表の `tests/*_test.go` は、testing-rules の `tests/integration/<category>/` に合わせて読み替える。
- **共有ライブラリの先送り（差分の理由）**: `shared/libs/go/logger`、`bridgeconfig`、`notify` は Part1〜3 では作らない。ログは arctic-tern の `logger` を使い、設定は各 feature の `internal/config` に置く。複数の feature で重複が出た時点で共有化する。
- **Go ツールチェーンおよび `arctic-tern` 依存の整合**: `github.com/axsh/arctic-tern` の `go.mod` は `go 1.27.0` および `replace github.com/maximhq/bifrost/core => github.com/axsh/bifrost/core ...` を宣言している。ローカル環境の Go バージョン（現在 `go 1.26.5`）との整合方針については仮決定としてバックログに登録済み（`backlog:9fbd489b-1649-48bc-a6fe-14740f49a88f`）。
- **ログ出力規約**: 共有パッケージおよび各 feature におけるログ出力はプロジェクト統一のロガーパッケージ（`shared/libs/go/logger`）経由とし、標準 `log` や `fmt.Print` の直接利用を禁止する。
- **コメント言語規約**: ソースコード内のコメントはすべて英語で記述する。

---

## 3. 実現方針 (Implementation Approach)

### 3.1 全体アーキテクチャと通信境界

```mermaid
flowchart TB
    subgraph Clients["外部クライアント / チャネル"]
        Mobile["Mobile Web UI (PWA)"]
        Push["Web Push Service"]
        SlackApp["Slack Workspace (将来)"]
    end

    subgraph Features["features/ (独立バイナリ群)"]
        Web["features/web (bin/web)\n- React/TS SPA (go:embed)\n- Bridge API / SSE Relay\n- Web Push Subscription"]
        Slack["features/slack (bin/slack, 将来枠)\n- Slack Bot / Event Bridge"]
        Agentd["features/agentd (bin/agentd)\n- arctic-tern/server 組み込み\n- CAWA (REST / SSE / WS)\n- Cursor アダプタ自動登録"]
    end

    subgraph Shared["shared/libs/go/ (ルートモジュール)"]
        CursorAdapter["codingagent/cursor\n(codingagent.Register)"]
        BridgeConfig["bridgeconfig\n(YAML 設定読込)"]
        Notify["notify\n(通知イベント抽象)"]
        Logger["logger\n(統一ロガー)"]
    end

    subgraph External["外部ランタイム / CLI"]
        Tern["github.com/axsh/arctic-tern\n(server / client/v1 / codingagent)"]
        CursorCLI["Cursor Headless CLI\n(agent -p --output-format stream-json)"]
        OtherCLI["Claude Code / Codex\n(arctic-tern built-in)"]
    end

    Mobile <-->|"HTTPS / SSE"| Web
    Web -->|"Web Push"| Push
    SlackApp <-->|"Slack API"| Slack

    Web -->|"CAWA REST / SSE\n(arctic-tern/client/v1)"| Agentd
    Slack -.->|"CAWA REST / SSE\n(arctic-tern/client/v1)"| Agentd

    Agentd --> CursorAdapter
    Agentd --> BridgeConfig
    Agentd --> Logger
    Web --> BridgeConfig
    Web --> Notify
    Web --> Logger
    Slack -.-> BridgeConfig
    Slack -.-> Notify
    Slack -.-> Logger

    CursorAdapter --> Tern
    Agentd --> Tern
    Web --> Tern
    CursorAdapter -->|"subprocess"| CursorCLI
    Tern -->|"subprocess"| OtherCLI
```

### 3.2 ディレクトリ構成

リポジトリ全体のディレクトリ構成を以下とする。

```text
personal-aidev-bridge/
├── go.mod                                  # ルート Go モジュール: github.com/po-ku/personal-aidev-bridge
├── go.sum
├── bin/                                    # [gitignore] ビルド出力先 (agentd, web, 将来 slack)
├── tmp/                                    # [gitignore] 中間ファイル・実行ログ・PID
├── settings/                               # 環境別・サンプル設定 YAML
│   └── example/
│       ├── agentd.yaml                     # agentd + arctic-tern 設定サンプル
│       └── web.yaml                        # web ブリッジ・通知設定サンプル
├── shared/
│   └── libs/
│       └── go/                             # feature 横断の共有 Go パッケージ（ルートモジュール配下）
│           ├── codingagent/
│           │   └── cursor/                 # Cursor Headless CLI アダプタ (init で arctic-tern へ登録)
│           │       ├── init.go             # codingagent.Register("cursor", ...)
│           │       ├── adapter.go          # codingagent.CodingAgent / Session 実装
│           │       └── adapter_test.go
│           ├── bridgeconfig/               # 各 feature 共通の YAML 設定ロード・バリデーション
│           ├── notify/                     # 通知イベント型・配信インターフェース (Web Push / Slack 共通)
│           └── logger/                     # 統一ロガーラッパー (arctic-tern/shared/libs/go/logger 互換)
├── features/                               # 機能別独立バイナリ群（各ディレクトリに go.mod）
│   ├── agentd/                             # エージェント実行サーバ (bin/agentd)
│   │   ├── go.mod                          # github.com/po-ku/personal-aidev-bridge/features/agentd
│   │   ├── go.sum
│   │   ├── main.go                         # エントリポイント（cursor アダプタをブランクインポート）
│   │   ├── cmd/                            # CLI フラグ・サブコマンド構成
│   │   └── internal/                       # agentd 固有の起動・設定配線ロジック
│   ├── web/                                # モバイル Web UI & ブリッジ API サーバ (bin/web)
│   │   ├── go.mod                          # github.com/po-ku/personal-aidev-bridge/features/web
│   │   ├── go.sum
│   │   ├── main.go                         # エントリポイント
│   │   ├── cmd/                            # CLI フラグ・サーバ起動
│   │   ├── internal/                       # HTTP ハンドラ / CAWA クライアント連携 / SSE リレー / Web Push
│   │   ├── assets.go                       # //go:embed web/dist による静的アセット埋め込み（ビルドタグで --skip-frontend 時のフォールバック対応可）
│   │   └── web/                            # React + TypeScript + Vite SPA
│   │       ├── package.json
│   │       ├── tsconfig.json
│   │       ├── vite.config.ts
│   │       ├── src/                        # コンポーネント・API クライアント・CSS トークン
│   │       └── dist/                       # [gitignore] Vite ビルド出力（Go embed 対象）
│   └── slack/                              # [将来拡張枠] Slack 連携ブリッジ (bin/slack)
├── tests/                                  # 統合テスト専用 Go モジュール
│   ├── go.mod                              # github.com/po-ku/personal-aidev-bridge/tests
│   ├── go.sum
│   ├── arch_dependency_test.go             # モジュール境界・依存方向・命名規約の自動検証テスト
│   └── ...                                 # プロセス間統合テスト（agentd <-> web 疎通等）
├── scripts/
│   └── process/
│       ├── build.sh                        # 全体ビルド＋単体テスト（root + frontend + features/*）
│       └── integration_test.sh             # tests/ 統合テストランナー（--categories / --specify）
└── prompts/                                # 仕様書・実装計画・プロンプトマニフェスト（既存）
```

### 3.3 Go モジュール設計と依存関係

| モジュールパス | 配置場所 | 主な役割 | 依存先 |
| --- | --- | --- | --- |
| `github.com/po-ku/personal-aidev-bridge` | `/go.mod` | `shared/libs/go/...` 共有ライブラリ群の提供 | `github.com/axsh/arctic-tern`, `gopkg.in/yaml.v3` 等 |
| `github.com/po-ku/personal-aidev-bridge/features/agentd` | `features/agentd/go.mod` | `arctic-tern/server` + Cursor アダプタ実行バイナリ | ルートモジュール (`replace => ../../`), `github.com/axsh/arctic-tern` |
| `github.com/po-ku/personal-aidev-bridge/features/web` | `features/web/go.mod` | Web UI (`embed`) + ブリッジ API + Web Push | ルートモジュール (`replace => ../../`), `github.com/axsh/arctic-tern` (`client/v1`) |
| `github.com/po-ku/personal-aidev-bridge/tests` | `tests/go.mod` | リポジトリ横断の統合テスト・アーキテクチャ検証 | ルートモジュール (`replace => ../`), `github.com/axsh/arctic-tern` |

* **ローカル参照**: 各 `features/*/go.mod` は `replace github.com/po-ku/personal-aidev-bridge => ../../` を、`tests/go.mod` は `replace github.com/po-ku/personal-aidev-bridge => ../` を記述する。
* **外部 `replace` の伝播**: `github.com/axsh/arctic-tern` が持つ `replace github.com/maximhq/bifrost/core => github.com/axsh/bifrost/core ...` は Go の仕様上メインモジュール側に伝播しないため、`arctic-tern` を直接参照する各 `go.mod` にも同一の `replace` を記述する（バージョン整合の詳細は `backlog:9fbd489b-1649-48bc-a6fe-14740f49a88f` で追跡）。

### 3.4 各コンポーネントの責務境界

1. **`shared/libs/go/codingagent/cursor`**
   - `arctic-tern/shared/libs/go/codingagent` の `CodingAgent` / `Session` を実装する。
   - `init()` で `codingagent.Register("cursor", ...)` を登録し、Cursor CLI バイナリ（`agent` または `cursor-agent`）が PATH 上に存在しない場合は `(nil, nil)` を返してグレースフルスキップする（`arctic-tern` の `claudecode` アダプタと同等契約）。
   - 本仕様で配置と登録契約を確定し、`stream-json` パーサ・セッション再開（`--resume`）・権限制御（`--sandbox` / `--force` / `--mode`）の実装詳細は後続の Cursor アダプタ仕様で定義する。

2. **`features/agentd`**
   - `github.com/axsh/arctic-tern/server` を組み込み起動する薄いホストバイナリ。
   - 起動時に `settings/` の YAML を読み込み、`server.New(server.WithConfigPath(...))` → `srv.Launch(ctx)` で CAWA および必要なサービスを起動する。
   - `shared/libs/go/codingagent/cursor` をブランクインポートすることで、`cursor` アダプタと `arctic-tern` 組み込みアダプタ（`claudecode`, `codex` 等）を同一の CAWA API 経由で提供する。

3. **`features/web`**
   - `features/agentd` が公開する CAWA エンドポイントへ `github.com/axsh/arctic-tern/client/v1` で接続する。
   - モバイル Web UI（React + TS + Vite）のビルド済み静的ファイルを `//go:embed` で配信する。
   - `features/web/web/` の静的アセット配信と `/api/...`（ヘルスチェック、エージェント・セッション一覧、SSE リレー、Push 購読管理）を同一オリジンで提供することで、CORS の煩雑化やモバイル PWA の Service Worker スコープ制約を回避する。
   - `--skip-frontend` での高速バックエンド検証時にも Go のコンパイルが通るよう、`features/web/web/dist/` が空または未生成でも壊れないプレースホルダ（例: `.gitkeep` またはビルドタグによる切り替え）を設ける。

4. **`scripts/process/build.sh` および `scripts/process/integration_test.sh`**
   - `scripts/process/build.sh` の拡張内容:
     - `--skip-frontend` オプションを追加（バックエンド Go モジュールのみの高速検証用。最終検証はフラグなし実行を必須とする）。
     - 実行順序: (1) ルート `go.mod` の単体テスト＋`go build ./...` → (2) `features/web/web/` のフロントエンド単体テスト＋Vite 本番ビルド（`--skip-frontend` 時はスキップ） → (3) `features/*/go.mod` の単体テスト＋`go build -o "$PROJECT_ROOT/bin/$feature_name" .`（現行の `./...` を `.` に修正し、サブパッケージを含む feature でも単一バイナリ出力が失敗しないようにする）。
   - `scripts/process/integration_test.sh` の拡張内容:
     - 既存の `--specify <Filter>` に加え、テストカテゴリを絞り込む `--categories <csv>`（初期カテゴリ例: `arch`, `common`, `agentd`, `web`）を将来拡張しやすい形でサポートする。

### 3.4a ワークスペースの切替とセッション分離

```mermaid
sequenceDiagram
    participant U as 利用者 (Web UI)
    participant W as features/web
    participant A as features/agentd (1 プロセス)
    participant F1 as ワークスペース A/.tern/
    participant F2 as ワークスペース B/.tern/

    U->>W: ワークスペース A を選ぶ
    W->>A: GET /sessions?work_dir=A
    A->>F1: record.json を読む
    A-->>W: A のセッションのみ
    U->>W: ワークスペース B に切替
    W->>A: GET /sessions?work_dir=B
    A->>F2: record.json を読む
    A-->>W: B のセッションのみ（A のセッションは含まない）
    U->>W: A のセッションを破棄
    W->>A: DELETE /sessions/{id}?work_dir=A
    A->>F1: .tern/{id}/ を削除
```

※ 上図のエンドポイントパスは例示である。`arctic-tern` 本体にはセッション削除 HTTP API が無いため、`features/agentd` が公開ポート（`-listen`）でリクエストを受け、`DELETE /api/v1/sessions/{id}?work_dir=...` のみを `agentd` の前段ハンドラ（`internal/discard`）で処理してディスク上の `.tern/{id}/` を削除し、それ以外のリクエストは内部ポート（`127.0.0.1:<agent_service.port>`）の `arctic-tern` `AgentService` へ転送する。

- 切替の状態は `features/web` 側だけが持ち、`agentd` は各リクエストの `work_dir` だけで判断する。`agentd` は「現在のワークスペース」を状態として持たない。
- `arctic-tern` の既定では、セッションは `{作業ディレクトリ}/.tern/{session_id}/` に保存される。`ListByWorkDir` はそのディレクトリの `.tern/` のみを読むため、ワークスペースごとの分離は保存先によって成立する。
- `features/agentd` は `shared/libs/go/codingagent/cursor` の Cursor CLI 起動時に `--workspace <作業ディレクトリ>` を渡す（Cursor CLI の `agent --workspace` オプション）。

### 3.5 設計上の重要な決定事項

| 決定事項 | 採用案 | 理由 |
| --- | --- | --- |
| プロセス構成 | 機能別バイナリ分離（`agentd` / `web` / 将来 `slack`） | エージェント実行（ローカル開発マシン常駐・CLI 権限あり）と Web UI・通知層（公開・リバースプロキシ配下）のライフサイクルとセキュリティ境界を分離できるため。 |
| Go モジュール構成 | ルート `go.mod` + `features/*/go.mod` + `tests/go.mod` | 既存の `features/README.md`・`shared/libs/README.md`・`build.sh` の規約および `arctic-tern` 本体の設計と完全一致し、feature ごとの依存分離が明確になるため。 |
| フロントエンド構成 | React + TypeScript (Vite) を `features/web/web/` に配置し Go `embed` | PWA・Web Push（Service Worker）・SSE ストリーミング UI を実装しやすく、実行時は `bin/web` 単体で配布・起動できるため。 |
| エージェント抽象 | `arctic-tern` の `codingagent.Register` を利用 | `arctic-tern` をフォークせずに Cursor Headless アダプタを追加でき、既存の CAWA API や他エージェント（Claude Code / Codex）もそのまま活用できるため。 |

---

## 4. 検証シナリオ (Verification Scenarios)

本仕様の完了は、以下の時系列シナリオがすべて自動検証で通過することをもって確認する。

1. **モジュール構造と依存境界の検証**
   1. ルート `go.mod`（`github.com/po-ku/personal-aidev-bridge`）、`features/agentd/go.mod`、`features/web/go.mod`、`tests/go.mod` が所定のモジュールパスで配置されている。
   2. `features/web` 配下のコードが `features/agentd` を直接 import していないこと、`shared/libs/go/` 配下のコードが `features/` を import していないことを静的解析テストで確認する。
   3. `.gitignore` により `bin/`, `tmp/`, `features/web/web/dist/`, `features/web/web/node_modules/` が追跡対象外であることを確認する。

2. **全体ビルドおよび単体テストの一貫実行**
   1. プロジェクトルートで `./scripts/process/build.sh` を実行する。
   2. ルートモジュール（`shared/libs/go/...`）の単体テストとコンパイルが成功する。
   3. `features/web/web/` のフロントエンド単体テストおよび Vite ビルドが成功し、`features/web/web/dist/` が生成される。
   4. `features/agentd` と `features/web` の単体テストが成功し、`bin/agentd` および `bin/web` が生成される。
   5. `./scripts/process/build.sh --skip-frontend` も正常終了することを確認する。

3. **Cursor アダプタ登録および `agentd` 起動確認**
   1. `shared/libs/go/codingagent/cursor` の単体テストで、`codingagent.Register("cursor", ...)` による登録および CLI 不在時のグレースフルスキップ契約を検証する。
   2. 統合テストで `bin/agentd` をテスト用設定（`settings/example/agentd.yaml` 相当）で一時ポート起動し、ヘルスチェック応答および正常終了（SIGINT/SIGTERM）を確認する。

4. **`web` バイナリの埋め込み SPA 配信および `agentd` 疎通確認**
   1. 統合テストで `bin/web` を一時ポート起動し、`/` への HTTP GET で埋め込まれた React SPA の HTML（`index.html`）が `200 OK` で返却されることを確認する。
   2. `/api/health` が `200 OK` を返し、設定された `agentd` URL との疎通状態（`agentd` 起動時／停止時）を正しく応答することを確認する。

5. **ワークスペース切替とセッションの継続・分離・破棄**（`agentd` は 1 プロセスのまま）
   1. 2 つの作業ディレクトリ `ws-a`、`ws-b`（テスト用の一時ディレクトリ）を用意し、両方をワークスペースとして `agentd` に扱わせる。
   2. ワークスペース `ws-a` でセッション `S-A` を作成し、メッセージを 1 件送る。
   3. Web UI の現在のワークスペースを `ws-b` に切り替え、`ws-b` のセッション一覧を取得する。`S-A` が含まれないことを確認する。
   4. `ws-b` でセッション `S-B` を作成する。
   5. ワークスペースを `ws-a` に戻す。`S-A` が一覧に残っており、`S-A` の続きから送信できることを確認する。
   6. `ws-a` の `S-A` を `ws-b` の指定で操作すると拒否されることを確認する。
   7. `ws-a` で `S-A` を破棄する。`ws-a/.tern/S-A/` がディスクから削除されていること、以後 `S-A` の再開が失敗することを確認する。
   8. 破棄後も `ws-b` の `S-B` が残っていることを確認する。
   9. `agentd` プロセスが再起動していないこと（PID が変わらないこと）を確認する。

---

## 5. テスト項目 (Testing for the Requirements)

### 5.1 要件と検証テストの対応表

| 要件 ID | 検証内容 | テスト種別 | 対象ファイル / 検証手段 |
| --- | --- | --- | --- |
| REQ-M1 | 全 `go.mod` のモジュールパス命名規約・`replace` 整合・ビルド可能性 | 統合テスト（アーキテクチャ検証） | `tests/arch_dependency_test.go` + `scripts/process/build.sh` |
| REQ-M2 | `bin/agentd` と `bin/web` の独立ビルド・個別起動・プロセス間疎通 | 統合テスト | `tests/integration/web/web_binary_test.go`、`tests/integration/agentd/agentd_workspace_test.go`（Plan Part2・Part3） |
| REQ-M3 | `features/*` 間直接 import 禁止・`shared/libs/go/*` → `features/*` 逆依存禁止 | 統合テスト（静的解析） | `tests/integration/repo/module_layout_test.go`（Plan Part1） |
| REQ-M4 | `codingagent/cursor` の `Register("cursor")` 契約・CLI 不在時グレースフルスキップ | 単体テスト | `shared/libs/go/codingagent/cursor/init_test.go`（Plan Part1） |
| REQ-M5 | React + TS + Vite の単体テスト・ビルドおよび `bin/web` の `//go:embed` 配信確認 | 単体テスト + 統合テスト | `features/web/web/src/App.test.tsx`、`features/web/internal/server/handler_test.go`、`tests/integration/web/web_binary_test.go`（Plan Part3） |
| REQ-M6 | `settings/*.yaml` の設定ロード検証および `.gitignore` の `bin/`・`tmp/` 除外 | 単体テスト + 統合テスト | `features/web/internal/config/config_test.go`（Plan Part3）、`tests/integration/repo/module_layout_test.go`（Plan Part1） |
| REQ-M7 | `build.sh`（通常および `--skip-frontend`）と `integration_test.sh`（`--categories`）の正常動作 | パイプライン検証 | `scripts/process/build.sh`、`scripts/process/integration_test.sh`（Plan Part1・Part3） |
| REQ-W1 | ワークスペースの切替（`work_dir` 指定での一覧取得、`agentd` 再起動なし） | 統合テスト | `tests/integration/agentd/agentd_workspace_test.go`、`tests/integration/web/web_binary_test.go`（`TestWebSwitchKeepsAgentdRunning`） |
| REQ-W2 | セッションの完全分離（他ワークスペースのセッション ID は 404） | 単体テスト + 統合テスト | `features/agentd/internal/discard/handler_test.go`、`tests/integration/agentd/agentd_workspace_test.go` |
| REQ-W3 | 切替でセッションが残り、再起動後も見える | 統合テスト | `tests/integration/agentd/agentd_workspace_test.go` |
| REQ-W4 | セッション破棄でディスク上の `.tern/<id>/` が削除され、再開できない | 単体テスト + 統合テスト | `features/agentd/internal/discard/handler_test.go`、`tests/integration/agentd/agentd_workspace_test.go` |
| REQ-S1 | 簡易認証（web の入口）と、Tailscale によるネットワーク隔離。agentd は loopback のみ | 単体テスト + 統合テスト | `features/web/internal/auth/auth_test.go`（Plan Part3） |
| REQ-W5 | 対象ワークスペースの登録 | 未決（`backlog:5ded9480-a52f-43b7-a0bf-aff566caa175`） | 本仕様では対象外 |

### 5.2 ビルド・全体検証コマンド

本仕様の実装完了後は、以下のプロジェクト標準スクリプトを用いて自動検証を行う（生の `go build` / `go test` / `npm run build` の直接実行は行わない）。

1. **全体ビルド＋単体テスト（Go ルート・フロントエンド・各 feature）**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **高速バックエンド検証（開発中のフィードバック用）**:
   ```bash
   ./scripts/process/build.sh --skip-frontend
   ```

3. **統合テスト（アーキテクチャ・依存境界の検証）**:
   ```bash
   ./scripts/process/integration_test.sh --specify "TestArch"
   ```

4. **統合テスト（`agentd` / `web` プロセス起動・埋め込み SPA 配信・疎通検証）**:
   ```bash
   ./scripts/process/integration_test.sh --specify "TestAgentd|TestWebEmbed|TestBridgeHealth"
   ```

5. **統合テスト（ワークスペース切替・セッション分離・継続・破棄）**:
   ```bash
   ./scripts/process/integration_test.sh --specify "TestWorkspace"
   ```

> 注記: `scripts/process/integration_test.sh` に `--categories` オプションを実装した後は、影響範囲に応じて `--categories "common"` や `--categories "web"` のようにカテゴリ指定を併用する。
