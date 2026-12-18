# 000: Claude Code（`claudecode`）エージェント対応

> **関連**: [000-ModuleAndDirectoryArchitecture.md](../../feat-core/ideas/000-ModuleAndDirectoryArchitecture.md)（`codingagent.Register` / blank import）、[001-WebChatAndStreaming.md](../../feat-core/ideas/001-WebChatAndStreaming.md)（セッション作成・SSE）、[002-SessionListUX-SandboxDefault.md](../../main/ideas/002-SessionListUX-SandboxDefault.md)（新規セッション UI）  
> **現状コード**: `features/agentd/main.go`（`cursor` のみ blank import）、`features/web/web/src/api/sessions.ts`（`agent` 既定 `"cursor"`）、`features/web/web/src/components/NewSessionForm.tsx`（agent 選択なし）、`github.com/axsh/arctic-tern/.../codingagent/claudecode`（組み込みアダプタ・未有効化）

## 1. 背景 (Background)

personal-aidev-bridge のコーディングエージェント実行は arctic-tern の CAWA（`codingagent.Register`）に載せており、本リポジトリでは Cursor Headless CLI 向けアダプタ `shared/libs/go/codingagent/cursor` だけを `agentd` から blank import している。そのため Web UI / API から使える agent は実質 **`cursor` のみ**である。

一方 arctic-tern 本体には Claude Code CLI（`claude`）向けの組み込みアダプタ **`claudecode`** が既にある（`LookPath("claude")` 成功時のみ登録、CLI 不在時はグレースフルスキップ）。feat-core の設計でも「cursor を追加しつつ組み込みの `claudecode` / `codex` 等を同一 CAWA で使う」と書いてあるが、**`agentd` が `claudecode` を import していない**ため実行時に登録されない。

加えて SPA の新規セッション作成は `agent: "cursor"` をハードコードしており、登録済み agent を選ぶ UI も無い。Claude Code を使いたい利用者は、ホストに `claude` があってもブリッジ経由では開始できない。

本仕様の範囲は次に限定する。

- `claudecode` の **有効化**（arctic-tern 組み込みの blank import）
- Web UI / クライアントでの **agent 選択**と表示
- 導入ドキュメントと自動化試験

**含めない**: Claude Code アダプタ本体の再実装、stream-json パーサの自前移植、Codex 等の他 agent 対応、モデル一覧 UI の本格化。

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-C1: `agentd` で `claudecode` を登録可能にする**
  - `features/agentd/main.go` で arctic-tern の `codingagent/claudecode` を blank import し、`codingagent.Register("claudecode", ...)` が起動時に走る経路を持つこと。
  - ホスト PATH に `claude` が無い場合は arctic-tern 既存契約どおり登録をスキップし、`agentd` 自体は起動すること（`cursor` と同様）。
  - Claude Code アダプタの実装・パーサ・権限フラグ写しは **本リポジトリに複製しない**（upstream `claudecode` に委譲）。

- **REQ-C2: 利用可能な agent 一覧を SPA が取得できる**
  - SPA から CAWA `GET /api/v1/agents` を呼び、登録済み agent 名の一覧を得ること（`web` → `agentd` front proxy 経由で到達可能であること。追加の専用 API は作らない）。
  - 取得失敗時は、少なくとも既知のフォールバック（例: `["cursor"]`）で新規作成 UI を壊さないこと。

- **REQ-C3: 新規セッション作成時に agent を選べる**
  - `NewSessionForm` に agent 選択 UI を追加し、選択値を `createSession(..., { agent })` 経由で `POST /api/v1/sessions` の `agent` に送ること。
  - 既定 agent は **`cursor`**（互換）。`claudecode` が登録されているときだけ選択肢に出す。 — `backlog:5164e6b4-395d-417b-9aae-a8b14da5e617`
  - `createSession` で `agent` 省略時のフォールバックも `"cursor"` のまま維持すること。

- **REQ-C4: セッション一覧でどの agent か判別できる**
  - 一覧ラベルに `agent_name`（レジストリ名。例: `cursor` / `claudecode`）を含めること。 — `backlog:ced60de4-b2b5-4d8d-9759-34f220cacc64`
  - 既存の sandbox / status / 短縮 ID / 追番の表示契約は壊さないこと。

- **REQ-C5: 導入ドキュメントに Claude Code を任意前提として書く**
  - README（または同等の導入節）に、任意で Claude Code CLI（`claude`）を PATH に置くと `claudecode` が使えること、agent 選択の概要を追記すること。
  - Cursor CLI 必須・Tailscale 必須の前提は変更しない。

### 2.2 任意要件 (Nice to Have)

- **REQ-C6: 選択 UI の表示名を人間向けにする**
  - レジストリ名 `claudecode` の表示を「Claude Code」などにマッピングしてもよい（送信値は必ず `claudecode`）。
- **REQ-C7: 前回選択 agent の記憶**
  - localStorage 等で前回選択を覚えるのは本仕様の必須ではない（`backlog:5164e6b4-395d-417b-9aae-a8b14da5e617` の選択肢 C）。含めない場合は実装計画からも外す。

### 2.3 非要件 (Out of Scope)

- `shared/libs/go/codingagent/claudecode` を本リポジトリに新設して upstream をフォーク／コピーすること。
- Codex その他の組み込み agent の有効化。
- Claude 固有の sandbox フラグ写しの再設計（upstream `BuildArgs` / `BuildEnv` の契約に従う）。
- モデル選択 UI（`GET /api/v1/models`）の本格実装。

## 3. 実現方針 (Implementation Approach)

### 3.1 全体方針

```mermaid
flowchart LR
  SPA["features/web SPA"] -->|"GET /api/v1/agents"| Front["agentd front proxy"]
  SPA -->|"POST /api/v1/sessions agent=claudecode"| Front
  Front --> Tern["arctic-tern agentservice"]
  Tern --> Reg["codingagent registry"]
  Reg --> Cursor["cursor adapter\n(this repo)"]
  Reg --> Claude["claudecode adapter\n(arctic-tern)"]
  Claude --> CLI["claude CLI on PATH"]
  Cursor --> AgentCLI["agent / cursor-agent"]
```

1. **登録**: `features/agentd/main.go` に  
   `_ "github.com/axsh/arctic-tern/shared/libs/go/codingagent/claudecode"` を追加する。  
   既存の cursor blank import は残す。
2. **一覧 API 利用**: SPA に薄い `listAgents()`（または同等）を追加し、`GET /api/v1/agents` の応答から名前配列を取る。
3. **UI**: `NewSessionForm` が agents 配列を受け取り（または自前 fetch）、`<select>` で選ばせる。`App.tsx` の `handleCreateSession` が `sandboxMode` に加え `agent` を渡す。
4. **一覧表示**: `formatSessionListLabel` が `agent_name` を含める。欠落時は `unknown` 相当の扱いを決め、試験で固定する。
5. **試験**: Go 側は「`claude` が PATH にある／無い」を一時 PATH で制御するのではなく、**blank import 後に registry / CreateSession 経路が `claudecode` を受け付けること**を、フェイク CLI または登録有無の観測で検証する。SPA は vitest で agent 選択と POST body を検証する。

### 3.2 設計上の重要決定

| 決定 | 内容 | 理由 |
| :--- | :--- | :--- |
| アダプタ実装の所在 | arctic-tern `claudecode` を再利用 | 既に Register / stream-json / resume 契約があり、本リポでの二重実装を避ける |
| レジストリ名 | API・永続化は `claudecode` | upstream の `Name()` / Register キーと一致させる |
| 既定 agent | `cursor` | 既存利用者・試験・ドキュメントの互換 — `backlog:5164e6b4-395d-417b-9aae-a8b14da5e617` |
| sandbox UI | 現行 3 値を維持し、写しは各 adapter に委譲 | Claude 側写しは upstream 契約。本仕様で再マッピングしない |
| fixture-first | Claude stream の自前 fixture は不要 | パーサを本リポで持たないため |

### 3.3 主要コンポーネント

| 場所 | 変更概要 |
| :--- | :--- |
| `features/agentd/main.go` | `claudecode` blank import |
| `features/web/web/src/api/` | `listAgents` 追加、`createSession` は既存 `agent` 引数を UI から渡す |
| `NewSessionForm.tsx` / `App.tsx` | agent 選択 UI と create 配線 |
| `sessionListLabel.ts` | ラベルに `agent_name` |
| `README.md` | 任意前提として Claude Code CLI |
| 試験 | agentd / web 統合、vitest、必要なら repo レイアウトの記述更新 |

## 4. 検証シナリオ (Verification Scenarios)

1. ホストに Cursor CLI のみあり `claude` が無い状態で `bin/agentd` を起動する → 起動成功。`GET /api/v1/agents` に `cursor` があり `claudecode` は無い（またはスキップ結果と一致）。
2. PATH にフェイクまたは実 `claude` を置いて `agentd` を起動する → `GET /api/v1/agents` に `claudecode` が含まれる。
3. Web UI でワークスペースを選び、新規セッションフォームを開く → agent 選択肢に登録済み名が出る。既定は `cursor`。
4. agent を `claudecode`、権限を `workspace-write` にして作成する → セッションが作られ、一覧ラベルに `claudecode` が見える。
5. そのセッションで短いターン（例: 「1+1は？」）を送り、SSE でテキストまたは結果が届く（実 CLI がある環境での手動／半自動確認。CI ではフェイクまたは登録経路試験で代替可）。
6. agent 未選択相当（API 直叩きで `agent` 省略）→ 従来どおり `cursor` として作成される。
7. `claude` が無いホストで `agent: "claudecode"` を POST する → 未知／未登録としてエラーになり、`cursor` セッション作成は引き続き成功する。

## 5. テスト項目 (Testing for the Requirements)

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. agentd 統合（`claudecode` 登録・セッション作成経路）:
   `scripts/process/integration_test.sh --categories "agentd" --specify "Workspace|Agent|Session|Claude|claudecode"`

3. web 統合（agents プロキシ到達・セッション作成が agent を受け付けること）:
   `scripts/process/integration_test.sh --categories "web" --specify "Session|Agent|Workspace|Binary"`

4. モジュール境界（必要なら記述更新後）:
   `scripts/process/integration_test.sh --categories "repo" --specify "Module|Dependency"`

### 要件と試験の対応

| 要件 | 検証手段 |
| :--- | :--- |
| REQ-C1 | `agentd` 起動＋`GET /api/v1/agents`（または同等の登録観測）。CLI 不在でも起動する試験。blank import 追加のコンパイル／統合 |
| REQ-C2 | SPA vitest（listAgents mock）＋ web 統合で `/api/v1/agents` が 200 |
| REQ-C3 | `NewSessionForm` / `sessions.ts` / `App` の vitest。POST body に選択 `agent` が載ること |
| REQ-C4 | `sessionListLabel` の vitest（`claudecode` を含むラベル） |
| REQ-C5 | README 差分のレビュー（自動化はリンク／文言の存在チェックがあれば尚、無ければ build 対象外のドキュメント確認） |
| リグレッション | `scripts/process/build.sh`（Go 単体＋ vitest）。既存 cursor 既定の sessions 試験が緑のまま |

### 試験方針の注意

- 実 `claude` を CI に必須にしない。登録スキップ契約と、フェイクバイナリまたは「import により factory が載る」ことの検証を優先する。
- Claude の stream-json fixture を本リポジトリに増やさない（アダプタ非所有）。
- `integration_test.sh` のオプション無し全カテゴリ実行は本仕様の日常検証に使わない。
