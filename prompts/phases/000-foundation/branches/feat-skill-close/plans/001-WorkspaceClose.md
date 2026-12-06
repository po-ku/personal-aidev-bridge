# 001-WorkspaceClose

> **状態**: **仕様変更により要改訂（未実装のまま保留）**。判断・audit はクローズ専用 `ws-close` ではなく [001-AuditAndPolicyKnowledge](../ideas/001-AuditAndPolicyKnowledge.md) に切り出した。本計画は新仕様承認後に書き直すか置き換える。  
> **Source Specification**: [000-PRPrepareAndWorkspaceClose.md](../ideas/000-PRPrepareAndWorkspaceClose.md)（知識詳細は idea 001）  
> **本計画の範囲（旧）**: **`workspace-close` + `ws-close` 知識DB MVP + マージ確認 / 再起動スクリプト**。`pr-prepare` は [000-PRPrepare.md](000-PRPrepare.md) で実装済みのため本計画の対象外。

## Goal Description

マージ後のワークスペースクローズ手順をエージェント向けスキル `workspace-close` として固定する。ローカル資産の取り込み判断は新規知識DB `ws-close`（lookup / upsert / audit 最小）に置き、マージ確認と root の agentd/web 再起動は専用スクリプトへ切り出し、最後に既存 `tt close` で破棄する。`tt` への新サブコマンドは追加しない。

## User Review Required

1. **CLI 入口名**: 本計画では目的別 CLI を `features/ws-close` → `bin/ws-close` とする（`tt kdb` が非 builtin に転送するのは `status|distill|dump|merge|pack` のみのため、lookup/upsert/audit は独立バイナリ）。別名（例: `bin/kdb-ws-close`）を望む場合は指示ください。
2. **audit の Git 正本化**: MVP では audit を `shared/kdb/ws-close/data/audit.jsonl`（gitignore）のみとし、corpus への pack は先送り backlog（`backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`）に残す。今すぐ corpus へ載せる必要があれば指示ください。
3. **シードポリシー初期 `action`**: REQ-O2 として既知カテゴリを corpus にシードする。初期値は `vapid_env` / `push_subscriptions` / `other_local` = `ask`、`workspaces_yaml` / `backlog_data` = `skip`。変更があれば指示ください。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-C1: 別スキル（本計画は `workspace-close` を追加） | Proposed Changes > `workspace-close.md`。`pr-prepare` は済 |
| REQ-C2: `tt` 新サブコマンドなし。Cursor 以外でも同じ手順 | `bin/ws-close` + スクリプト。スキルはコマンド名のみ |
| REQ-W1: root 実行、対象未指定はユーザー確認 | `workspace-close.md` Logic |
| REQ-W2: 未マージは失敗終了（強制 close なし） | `scripts/utils/check_pr_merged.sh` + repo 統合テスト |
| REQ-W3: root main で pull | `workspace-close.md` Logic |
| REQ-W4: 資産スキャン + 知識参照 + 初回/ask は確認 + audit | `bin/ws-close` scan/lookup/upsert/audit + スキル |
| REQ-W5: キーは category + path_glob。判定主キーは category | `PolicyRecord` / `Lookup` |
| REQ-W6: `shared/kdb/ws-close/`、CLI 経由、lookup/upsert/audit 最小 | `features/ws-close` + registry + corpus seed |
| REQ-W7: 取り込み後に再起動スクリプト | `scripts/utils/restart_root_apps.sh` |
| REQ-W8: 最後に `tt close <feature>`。リモート削除は必須外 | `workspace-close.md`（静的検査）。実 close は CI 必須外 |
| REQ-O2: push 関連シード | corpus `policies/chunk-0000.json` |
| REQ-P1〜P4 / REQ-O1 | **本計画では実装しない**（000-PRPrepare で完了） |
| 制約: 強制 close / KDB 正式四段階 / 実 Bugbot E2E は対象外 | Verification Plan で明示 |
| 検証シナリオ 4.2 | Verification Plan + CLI/スクリプト統合。4.1 は対象外 |

## Proposed Changes

依存関係順・テスト先行（TDD）。`_test.go` を実装より先に記述する。

### 1. ws-close 知識ストア（Go）

新規 feature モジュール `features/ws-close`（`build.sh` が `bin/ws-close` を生成）。

#### データ構造（仕様 §3.2 を継承・具体化）

```go
package store

// Action is the next-time policy for a category.
// Allowed: "ask" | "auto_copy" | "skip"
type Action string

const (
	ActionAsk      Action = "ask"
	ActionAutoCopy Action = "auto_copy"
	ActionSkip     Action = "skip"
)

// PolicyRecord is a judgment stored in ws-close.
// Lookup primary key is Category; PathGlob disambiguates and is shown to users/audit.
type PolicyRecord struct {
	UUID      string `json:"uuid"`       // RFC4122, issued once at create
	Category  string `json:"category"`  // e.g. "vapid_env"
	PathGlob  string `json:"path_glob"` // e.g. "tmp/vapid.env"
	Action    Action `json:"action"`
	Reason    string `json:"reason"`
	UpdatedAt string `json:"updated_at"` // RFC3339 UTC
}

// AuditEvent is an append-only close decision log (MVP: data/ only, not packed).
type AuditEvent struct {
	UUID     string `json:"uuid"`
	At       string `json:"at"` // RFC3339 UTC
	Branch   string `json:"branch"`
	Path     string `json:"path"`     // concrete path under work/<branch>/
	Category string `json:"category"`
	Decision string `json:"decision"` // "copy" | "skip" | "ask_declined" | ...
	Copied   bool   `json:"copied"`
	Note     string `json:"note"`
}

// Candidate is a scanned local asset classified into a category.
type Candidate struct {
	Path     string `json:"path"` // repo-relative path inside the worktree
	Category string `json:"category"`
	Exists   bool   `json:"exists"`
}

// LookupResult is CLI JSON for policy-lookup.
type LookupResult struct {
	OK       bool          `json:"ok"`
	Found    bool          `json:"found"`
	Policy   *PolicyRecord `json:"policy,omitempty"`
	Category string        `json:"category"`
	Path     string        `json:"path,omitempty"`
}
```

#### カテゴリ分類（ハードコードしすぎないが MVP の既定マップ）

スキャン時、次の規則で `Category` を付与する（未知は `other_local`）:

| Category | PathGlob（既定） | 初期 seed action | 備考 |
| :--- | :--- | :--- | :--- |
| `vapid_env` | `tmp/vapid.env` | `ask` | コピー推奨候補 |
| `push_subscriptions` | `settings/push_subscriptions.yaml` | `ask` | コピー推奨候補 |
| `workspaces_yaml` | `settings/workspaces.yaml` | `skip` | 無編集コピー禁止 |
| `backlog_data` | `shared/kdb/backlog/data/**` | `skip` | corpus と重複しがち |
| `other_local` | `*`（フォールバック） | （シード無し・無ければ ask） | その他未追跡・ローカル限定 |

分類関数:

```go
// ClassifyPath maps a worktree-relative path to a category.
// Matching is slash-normalized; more specific globs win before other_local.
func ClassifyPath(relPath string) (category string, pathGlob string)
```

#### 置き場

| パス | 役割 |
| :--- | :--- |
| `shared/kdb/ws-close/corpus/policies/chunk-0000.json` | Git 正本のポリシー配列 |
| `shared/kdb/ws-close/corpus/manifest.json` | `{kdb:"ws-close", format_version:1, chunks:[...]}` |
| `shared/kdb/ws-close/data/policies.json` | 作業キャッシュ（gitignore） |
| `shared/kdb/ws-close/data/audit.jsonl` | append-only audit（gitignore） |
| `tmp/kdb/ws-close/` | dump 先（MVP stub） |

#### [NEW] `features/ws-close/internal/store/store_test.go`
*   **Description**: ポリシー lookup/upsert と audit append/list を一時ディレクトリで失敗ファースト検証する。
*   **ケース（テーブル駆動）**:
    1. `Lookup` — 空ストア → `Found=false`
    2. `Upsert` 新規 → UUID 発行、`UpdatedAt` 設定、同 `Category` で `Lookup` 成功
    3. `Upsert` 既存 Category → UUID 維持、`Action`/`Reason`/`UpdatedAt` 更新（path_glob も更新可）
    4. `Lookup` は **Category 主キー**（PathGlob が違っても Category 一致で hit）
    5. `AppendAudit` → ファイル末尾に 1 JSON 行、`ListAudit(branch="")` で全件、`ListAudit(branch=X)` でフィルタ
    6. 不正 `Action`（空や `copy`）→ エラー
    7. `ClassifyPath` — 上表の各パス → 期待 Category。未知 `tmp/foo.log` → `other_local`
*   **Logic**: `t.TempDir()` を root に `Open(root)`。`t.Parallel()` 可。

#### [NEW] `features/ws-close/internal/store/store.go`
*   **Description**: JSON ファイルストア実装。
*   **Technical Design**:
    ```go
    type Store struct {
        Root string // shared/kdb/ws-close
    }

    func Open(root string) (*Store, error)

    func (s *Store) Lookup(category string) (PolicyRecord, bool, error)
    func (s *Store) Upsert(in PolicyRecord) (PolicyRecord, error) // empty UUID => mint; require Category+Action
    func (s *Store) ListPolicies() ([]PolicyRecord, error)

    func (s *Store) AppendAudit(ev AuditEvent) (AuditEvent, error) // empty UUID/At => mint
    func (s *Store) ListAudit(branch string) ([]AuditEvent, error)

    func (s *Store) EnsureDataFromCorpus() error // data が空なら corpus policies を展開
    ```
*   **Logic**:
    *   `policies.json` は `{"policies":[...]}`。書き込みは temp + rename。
    *   `audit.jsonl` は 1 行 1 JSON。Append は `O_APPEND`。
    *   `EnsureDataFromCorpus`: `data/policies.json` が無いか空配列なら `corpus/policies/chunk-*.json` を読み data へ書く。
    *   エージェントが data を直編集する前提は置かない（CLI 経由）。

#### [NEW] `features/ws-close/internal/store/classify.go`
*   **Description**: `ClassifyPath` と既定 PathGlob 表。
*   **Logic**: より具体的な glob を先に試し、どれにも当たらなければ `other_local` / `*`。

### 2. ws-close CLI

#### [NEW] `features/ws-close/internal/cli/cli_test.go`
*   **Description**: サブコマンドを実行し、stdout JSON / exit code / help を検証。
*   **ケース**:
    1. `help` / `help policy-lookup` → exit 0、Markdown に `Purpose` / `When to use` / … / `Read next`
    2. `policy-lookup --category vapid_env`（空）→ `{"ok":true,"found":false,...}` exit 0
    3. `policy-upsert --category vapid_env --path-glob tmp/vapid.env --action ask --reason "..."` → ok + uuid
    4. 再 upsert で action=`auto_copy` → 同 uuid、action 更新
    5. `audit-append --branch feat-x --path tmp/vapid.env --category vapid_env --decision copy --copied` → ok
    6. `audit-list --branch feat-x` → 1 件
    7. `policy-upsert --action nope` → exit 2（usage）または 1、`ok:false`
    8. `scan --worktree <dir>` — 一時 worktree に `tmp/vapid.env` を置き、候補 JSON に `vapid_env` が含まれる

#### [NEW] `features/ws-close/internal/cli/cli.go` / `help.go`
*   **Description**: 目的別サブコマンド。成功は stdout の JSON 一つ。help は英語・固定見出し（knowledge-database 契約）。
*   **Technical Design（CLI 形状）**:
    ```text
    bin/ws-close help
    bin/ws-close help <topic>
    bin/ws-close policy-lookup  --category CAT [--root DIR]
    bin/ws-close policy-upsert  --category CAT --path-glob GLOB --action ask|auto_copy|skip --reason TEXT [--root DIR]
    bin/ws-close policy-list    [--root DIR]
    bin/ws-close audit-append   --branch B --path P --category C --decision D [--copied] [--note TEXT] [--root DIR]
    bin/ws-close audit-list     [--branch B] [--root DIR]
    bin/ws-close scan           --worktree DIR [--root DIR]
    bin/ws-close status|distill|dump|merge|pack   # MVP: 薄い成功 JSON（正式化は先送り）
    ```
*   **既定 `--root`**: リポジトリ root 相対 `shared/kdb/ws-close`（cwd から `git rev-parse --show-toplevel` で解決）。
*   **Exit codes**: 0 success / 1 business / 2 usage。
*   **scan Logic**:
    1. `worktree` 配下で既定 PathGlob 群を存在チェック / Glob。
    2. 加えて `git -C worktree status --porcelain -uall` の未追跡・ignored のうち、候補になりうるローカル資産（`tmp/*`、`settings/*`、`shared/kdb/*/data/**`、`.tern/**`）を候補化。
    3. 各候補を `ClassifyPath` → JSON `{"ok":true,"candidates":[...]}`。
    4. **コピー自体は CLI が行わない**（スキルが確認後に `cp` を実施）。CLI は判定と記録のゲート。

#### [NEW] `features/ws-close/main.go` / `go.mod`
*   **Description**: `cli.Main(os.Args)` 入口。  
*   **go.mod**: `module github.com/po-ku/personal-aidev-bridge/features/ws-close`（既存 feature と同様）。依存は標準ライブラリ + 必要なら `github.com/google/uuid`。

### 3. registry / gitignore / corpus seed

#### [NEW] `shared/kdb/registry.yaml`
*   **Description**: `ws-close` を追跡対象に登録。
*   **Technical Design**:
    ```yaml
    version: 1
    kdbs:
      - id: ws-close
        module_path: shared/kdb/ws-close
        corpus_path: shared/kdb/ws-close/corpus
        status_cmd: "./bin/ws-close status"
        distill_cmd: "./bin/ws-close distill"
        dump_cmd: "./bin/ws-close dump"
        merge_cmd: "./bin/ws-close merge"
        pack_cmd: "./bin/ws-close pack"
    ```

#### [MODIFY] `.gitignore`
*   **Description**: ws-close / 他 KDB の data を無視。
*   **Logic**: 次を追加:
    ```
    # Knowledge DB working caches (corpus remains tracked)
    shared/kdb/*/data/
    ```

#### [NEW] `shared/kdb/ws-close/corpus/manifest.json` / `policies/chunk-0000.json`
*   **Description**: REQ-O2 シード。
*   **Logic（chunk 内容・UUID 固定）**:
    ```json
    [
      {
        "uuid": "e3c48d12-8329-47df-8636-6f3d01b504b2",
        "category": "vapid_env",
        "path_glob": "tmp/vapid.env",
        "action": "ask",
        "reason": "VAPID keys; regenerating forces device re-subscribe",
        "updated_at": "2026-12-05T00:00:00Z"
      },
      {
        "uuid": "1197c72d-b664-420a-b539-62d12f1a03a8",
        "category": "push_subscriptions",
        "path_glob": "settings/push_subscriptions.yaml",
        "action": "ask",
        "reason": "Device push subscriptions are gitignored local state",
        "updated_at": "2026-12-05T00:00:00Z"
      },
      {
        "uuid": "5a739f3b-7b08-4d69-8013-e7bbebb710bf",
        "category": "workspaces_yaml",
        "path_glob": "settings/workspaces.yaml",
        "action": "skip",
        "reason": "Contains worktree-absolute paths; never raw-copy",
        "updated_at": "2026-12-05T00:00:00Z"
      },
      {
        "uuid": "95227af9-ffc4-4554-a242-a6e36235c6a3",
        "category": "backlog_data",
        "path_glob": "shared/kdb/backlog/data/**",
        "action": "skip",
        "reason": "Working cache; corpus is the shared source of truth",
        "updated_at": "2026-12-05T00:00:00Z"
      }
    ]
    ```
*   `manifest.json` は backlog と同形（`kdb`, `format_version`, `content_hash`, `generated_at`, `chunk_size`, `chunks`）。`content_hash` は実装時に実ファイルから計算。

### 4. マージ確認スクリプト（REQ-W2）

#### [NEW] `tests/integration/repo/check_pr_merged_test.go`（先に書く）
*   **Description**: 偽 `gh` を PATH 先頭に置き、終了コードを固定する。
*   **ケース**:
    1. 偽 gh が `state=MERGED` → スクリプト exit 0、stdout JSON `ok:true`
    2. `state=OPEN` → exit 1、`ok:false`、not merged
    3. 引数なし → exit 2
*   **Logic**: `t.TempDir()` に `gh` スタブを書き `PATH=tmpdir:$PATH`。スクリプトは `GH_BIN`（既定 `gh`）を見る。

#### [NEW] `scripts/utils/check_pr_merged.sh`
*   **Description**: 対象ブランチの PR が MERGED か確認。未マージなら非 0。強制 close フラグは設けない。
*   **Logic**:
    ```bash
    #!/usr/bin/env bash
    set -euo pipefail
    BRANCH="${1:-}"
    [[ -n "$BRANCH" ]] || { echo '{"ok":false,"error":"usage: check_pr_merged.sh <branch>"}'; exit 2; }
    GH_BIN="${GH_BIN:-gh}"
    STATE="$("$GH_BIN" pr view "$BRANCH" --json state --jq .state)"
    if [[ "$STATE" == "MERGED" ]]; then
      echo "{\"ok\":true,\"branch\":\"$BRANCH\",\"state\":\"MERGED\"}"
      exit 0
    fi
    echo "{\"ok\":false,\"branch\":\"$BRANCH\",\"state\":\"$STATE\",\"error\":\"PR is not merged\"}"
    exit 1
    ```

### 5. 再起動スクリプト（REQ-W7）

#### [NEW] `tests/integration/repo/restart_root_apps_test.go`（先に書く）
*   **Description**: dry-run と pid ファイル更新を検証（実プロセス起動に依存しない）。
*   **ケース**:
    1. `--dry-run` → exit 0、stdout に stop/start 予定行。実バイナリが無くても成功。
    2. 偽 `bin/agentd` / `bin/web` と空の `tmp/` で本実行 → `tmp/agentd.pid` / `tmp/web.pid` が更新される。
    3. `tmp/vapid.env` があるとき、web 起動前に source されること（スタブが `PAB_VAPID_PUBLIC_KEY` の有無をログ）。
    4. 起動失敗（スタブ exit 1）→ スクリプト非 0。
*   **Logic**: 一時ディレクトリを `ROOT` として渡し、スクリプトは `ROOT` 環境変数（未設定時は自身から repo root 解決）を使う。

#### [NEW] `scripts/utils/restart_root_apps.sh`
*   **Description**: root の agentd / web を止めて起動し直す（README と矛盾しない）。
*   **Logic**:
    1. `ROOT` = `${ROOT:-$(git rev-parse --show-toplevel)}`（呼び出しは main 作業ツリーを想定）。
    2. `--dry-run` なら予定コマンドを表示して終了 0。
    3. Stop: `tmp/agentd.pid` / `tmp/web.pid` があれば `kill`（存在しない・死んでいる場合は警告して継続）。
    4. Start agentd: `"$ROOT/bin/agentd" -config` は `tmp/agentd.yaml` があればそれ、無ければ `settings/agentd.yaml`。listen 既定 `127.0.0.1:8787`。pid → `tmp/agentd.pid`、ログ → `tmp/agentd.log`。
    5. Start web: `tmp/vapid.env` があれば `set -a; source; set +a`。同様に `tmp/web.env` があれば source。`"\$ROOT/bin/web" -config` は `tmp/web.yaml` があればそれ、無ければ `settings/web.yaml`。pid → `tmp/web.pid`。
    6. 起動直後に pid 生存確認。失敗時 exit 1。
*   スキルは本スクリプト成功後のみ `tt close` へ進む。

### 6. workspace-close スキル（manifest 正本）

#### [NEW] `prompts/manifest/code_content/capabilities/workspace-close.md`
*   **Description**: マージ後 WS クローズの一連手順。
*   **Technical Design（frontmatter）**:
    ```yaml
    ---
    apiVersion: agent.meta/v1
    kind: capability
    id: workspace-close
    uid: dbc66dba-b769-4961-850f-eff86e0ca945
    title: Workspace Close
    description: >-
      After PR merge: confirm merged, pull main at repo root, scan worktree local
      assets via ws-close knowledge, copy with user/policy, restart root apps,
      then tt close.
    body: inline
    tags:
      - baseline
    scripts:
      - scripts/utils/check_pr_merged.sh
      - scripts/utils/restart_root_apps.sh
      - bin/ws-close
    ---
    ```
*   **Logic（スキル本文に書く手順。要約禁止）**:

    #### 起動契機
    *   ユーザーが「WS クローズ」「workspace close」「クローズして」等と依頼したとき。
    *   PR 作成依頼では本スキルを使わない（`pr-prepare` を使う）。

    #### Step 1 — 実行場所と対象（REQ-W1）
    1. **リポジトリ root（main 作業ツリー）** で実行する。worktree 内にいる場合は root へ移ってから進む。
    2. 対象ブランチが未指定なら **ユーザーに確認**する（暗黙のカレント推定をしない）。

    #### Step 2 — マージ確認（REQ-W2）
    1. `./scripts/utils/check_pr_merged.sh <branch>` を実行する。
    2. 非 0 なら **失敗終了**し、以降（copy / restart / `tt close`）を行わない。強制 close オプションは無い。

    #### Step 3 — pull（REQ-W3）
    1. root で `git checkout main`（既に main なら維持）。
    2. `git pull`（fast-forward 想定）。失敗したら報告して停止。

    #### Step 4 — スキャンと取り込み（REQ-W4 / W5 / W6）
    1. `./bin/ws-close scan --worktree work/<branch>`。
    2. 各候補について `./bin/ws-close policy-lookup --category <cat>`。
    3. `found=false` または `action=ask` → ユーザーに確認:
       - 今回コピーするか
       - 次回: `auto_copy` / `ask` / `skip`
       - 理由メモ
       - その後 `./bin/ws-close policy-upsert ...`
    4. `action=auto_copy` → 確認スキップして copy。
    5. `action=skip` → copy しない。
    6. `workspaces_yaml` は無編集 copy 禁止（MVP は skip 徹底。root 向け再編集が必要な場合はユーザー明示時のみ別手段）。
    7. copy 実施時: `cp` で `work/<branch>/<path>` → root `<path>`（親ディレクトリ作成）。
    8. 毎回 `./bin/ws-close audit-append`（`copied` true/false、`decision`、`note`）。

    #### Step 5 — 再起動（REQ-W7）
    1. `./scripts/utils/restart_root_apps.sh`。
    2. 失敗時は **`tt close` せず**報告して停止。

    #### Step 6 — 破棄（REQ-W8）
    1. `tt close <branch>`。
    2. リモートブランチ削除は必須に含めない（`tt close` の既存挙動に従う）。

    #### 制約
    *   本スキル用の新規 tt サブコマンドは追加しない・指示しない。
    *   フラグ詳細はスキルに写さず `./bin/ws-close help` / スクリプト `--help` を読む（knowledge-database 契約）。
    *   正本は manifest。`.cursor/skills/` 直編集禁止。展開は `tt prompt update`。

#### [NEW] `tests/integration/repo/skills_workspace_close_test.go`
*   **Description**: manifest 正本の必須語句を固定（実 `tt close` はしない）。
*   **ケース**:
    1. `prompts/manifest/code_content/capabilities/workspace-close.md` が存在し、`kind: capability` / `id: workspace-close`。
    2. 本文に `check_pr_merged.sh`・`restart_root_apps.sh`・`bin/ws-close`・`tt close`・`policy-lookup`・`audit-append`・未指定時のユーザー確認（例: `確認`）を含む。
    3. 本文に新規 tt サブコマンド指示（例: 文字列 `tt workspace-close`）が無いこと。禁則を書くときはその完全一致文字列を避ける（`pr-prepare` 静的検査と同様）。

### 7. build 連携

`scripts/process/build.sh` は `features/*/go.mod` を走査して `bin/{name}` を作るため、`features/ws-close` 追加だけで `bin/ws-close` がビルド対象になる。build.sh の改修は不要（特例が必要なら実装時に追記）。

### 8. README（運用参照）

#### [MODIFY] `README.md`
*   **更新内容**: Push 起動手順の近くに、root 再起動の定番として `./scripts/utils/restart_root_apps.sh` への一行参照を追加（手順の重複全文は避ける）。

## Step-by-Step Implementation Guide

1. [ ] **Red → Green: store**  
   - `features/ws-close/internal/store/*_test.go` を先に書き、`./scripts/process/build.sh --skip-frontend` で Red を確認。  
   - `store.go` / `classify.go` を実装して Green。
2. [ ] **Red → Green: CLI**  
   - `internal/cli/cli_test.go` → `cli.go` / `help.go` / `main.go` / `go.mod`。`bin/ws-close` 生成を確認。
3. [ ] **Corpus / registry / gitignore**  
   - seed・`registry.yaml`・`.gitignore` の `shared/kdb/*/data/`。`EnsureDataFromCorpus` を CLI テストで確認。
4. [ ] **Red → Green: check_pr_merged**  
   - `tests/integration/repo/check_pr_merged_test.go` → `scripts/utils/check_pr_merged.sh`。
5. [ ] **Red → Green: restart_root_apps**  
   - `tests/integration/repo/restart_root_apps_test.go` → `scripts/utils/restart_root_apps.sh`。
6. [ ] **Red → Green: workspace-close スキル + 静的検査**  
   - `skills_workspace_close_test.go` → `prompts/manifest/.../workspace-close.md`。
7. [ ] **展開**  
   - `tt prompt update --target all`。生成 SKILL に手順が残ることを確認。
8. [ ] **README 一行参照**  
9. [ ] **Verification Plan を実行**し、**総合判定（testing-rules §9）** を本計画末尾に記録する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   `features/ws-close` 単体（store/cli）と `bin/ws-close` 生成を含むこと。

2. **Integration Tests（repo・選択実行）**:
   ```bash
   ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "repo" --specify "CheckPRMerged|RestartRootApps|SkillsWorkspaceClose|SkillsPRPrepare|ModuleLayout"
   ```
   *   **Log Verification**:
       *   `TestCheckPRMerged*` — MERGED=0 / OPEN=1 / usage=2
       *   `TestRestartRootApps*` — dry-run 成功、pid 更新、vapid source、起動失敗で非 0
       *   `TestSkillsWorkspaceClose*` — manifest 必須語句
       *   `TestSkillsPRPrepare*` — 既存 pr-prepare 回帰
       *   ModuleLayout — 新 feature 追加後も境界ルールを破らないこと

3. **E2E Tests**:  
   **本計画では新規 E2E テストコードは追加しない。**  
   理由: GUI 変更なし。破壊的な実 `tt close` と実プロセス再起動の全系は仕様 §2.3 / §5 で CI 必須外。検証は CLI・スクリプト統合 + スキル静的検査で足りる。

4. **agentd / web カテゴリ**: 本体を変更しないため追加実行は不要。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序

| Step | 対象 | 試験 |
| :--- | :--- | :--- |
| C（末端） | `store` / `ClassifyPath` | `store_test.go` |
| B | `bin/ws-close` CLI JSON 契約 | `cli_test.go` |
| B' | `check_pr_merged.sh` / `restart_root_apps.sh` | repo 統合 |
| A | スキル正本の必須手順 | `skills_workspace_close_test.go` |
| （手動） | 仕様 4.2 の一連 | 総合判定の補助のみ |

#### 観点チェックリスト（§8.3）

| # | 観点 | 本計画での確認 |
|---|------|----------------|
| 1 | 正常系 | lookup/upsert/audit、MERGED=0、dry-run restart、スキル必須語句 |
| 2 | 異常系・境界 | 不正 action、未マージ、usage、起動失敗、空ストア |
| 3 | 外部連携 | 偽 gh、一時 FS、pid ファイル、corpus→data |
| 4 | データ一貫性 | upsert 後 lookup、audit append 後 list |
| 5 | 状態遷移 | ask→upsert(auto_copy) 後の次回 lookup |
| 6 | 設定・構成 | `--root`、registry、gitignore data |
| 7 | 副作用 | audit が policies を壊さない、restart 失敗で close しない（スキル記述） |

#### セルフレビュー結果（§8.4）

1. **網羅性**: Must（W1〜W8 / C1 の workspace-close 分 / C2 / O2）の自動可能範囲をカバー。W8 実 close と 4.2 一連はスキル＋手動。  
2. **証拠の十分性**: CLI は JSON フィールド、スクリプトは exit code、スキルは必須文字列。  
3. **迂回排除**: 偽 gh を PATH 注入。restart は `ROOT` 下のスタブ bin。静的検査は manifest 正本。  
4. **依存関係**: store → CLI → スクリプト/スキルの順で Red/Green。  

**判定**: 上記グリーンなら本計画スコープの自動証拠として十分。

### 総合判定プロセス（testing-rules §9）

全自動テスト成功後、実装者は §9.2 を確認し、計画書末尾に §9.3 フォーマットで記録する。

（実装完了時に記入）

```markdown
### 総合判定結果

**判定**: （実装後に記入）

#### テスト結果サマリ
- 全テスト数: 
- 成功: 
- 失敗: 
- 事実上スキップ: 

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト |  |  |
| 2 | 部分的なエラー |  |  |
| 3 | 迂回処理による偽成功 |  |  |
| 4 | アダプタ・コンフィグ |  |  |
| 5 | テスト間依存 |  |  |
| 6 | カバレッジ妥当性 |  |  |
| 7 | 外部システム状態 |  |  |

#### 判定理由
（実装後に記入）
```

## Documentation

#### [MODIFY] `README.md`
*   **更新内容**: `restart_root_apps.sh` への一行参照（Proposed Changes §8）。

#### 展開メモ
*   `tt prompt update --target all`。正本は `prompts/manifest/code_content/capabilities/workspace-close.md`。

#### 既存仕様との関係
*   `prompts/specifications` 配下に更新対象なし。  
*   仕様 000 の pr-prepare 半面は [000-PRPrepare.md](000-PRPrepare.md) で完了済み。本計画で仕様 Must の workspace-close 半面を埋める。KDB 正式化は引き続き `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`。
