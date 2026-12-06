# 002-AuditAndPolicyKnowledge

> **Source Specification**: [001-AuditAndPolicyKnowledge.md](../ideas/001-AuditAndPolicyKnowledge.md)  
> **本計画の範囲**: 別 KDB `policy` / `audit`、別バイナリ `bin/policy` / `bin/audit`、policy 初回シード、独立スキャンヘルパ。  
> **含まない**: workspace-close オーケストレーション（マージ確認・pull・cp・restart・`tt close`・スキル本体）→ [003-WorkspaceClose.md](003-WorkspaceClose.md)。distill/正式 pack → `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`。

## Goal Description

汎用の policy（次回ルール）と audit（実施事実）を別知識DB・別 CLI として実装し、既知カテゴリの corpus シードと、worktree 候補列挙用の独立ヘルパ `scripts/utils/scan_local_assets.sh` を提供する。知識 CLI は永続化・照会のみで、クローズ実行は行わない。

## User Review Required

None.（KDB id / バイナリ名 / シード / スキャン置き場は仕様 001 で決着済み。）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-K1: 別 KDB・別バイナリ | `features/policy` → `bin/policy`、`features/audit` → `bin/audit` |
| REQ-K2: クローズ実行を含めない | CLI に cp/pull/restart/tt close を置かない。単体・統合で副作用なしを検証 |
| REQ-P1 / P2 | `PolicyRecord` + `bin/policy` lookup/upsert/list |
| REQ-A1 / A2 | `AuditEvent` + `bin/audit` append/list |
| REQ-S1 / S2 / S3 | `shared/kdb/policy`・`audit`、registry、help/JSON/exit、tt 新サブコマンドなし |
| REQ-O1: 初回シード | corpus seed + EnsureDataFromCorpus |
| REQ-O2: スキャンヘルパ | `scripts/utils/scan_local_assets.sh` + 分類ロジック |
| REQ-U1: workspace-close が呼ぶ | **本計画ではスキル本体を実装しない** → 003。本計画は CLI/ヘルパ API を固定 |
| distill / 正式 pack | 先送り（薄い pipeline スタブのみ） |

## Proposed Changes

依存関係順・テスト先行（TDD）。`_test.go` を実装より先に記述する。

### 1. policy ストア + CLI

#### データ構造（仕様継承）

```go
package store

type Action string

const (
	ActionAsk      Action = "ask"
	ActionAutoCopy Action = "auto_copy"
	ActionSkip     Action = "skip"
)

type PolicyRecord struct {
	UUID      string `json:"uuid"`
	Category  string `json:"category"`
	PathGlob  string `json:"path_glob"`
	Action    Action `json:"action"`
	Reason    string `json:"reason"`
	UpdatedAt string `json:"updated_at"` // RFC3339 UTC
}
```

#### [NEW] `features/policy/internal/store/store_test.go`
*   **ケース**: Lookup 空→not found; Upsert 新規で UUID; Upsert 同 category で UUID 維持・action 更新; Lookup は category 主キー; 不正 Action でエラー; EnsureDataFromCorpus が corpus を data へ展開。

#### [NEW] `features/policy/internal/store/store.go`
```go
type Store struct{ Root string } // shared/kdb/policy
func Open(root string) (*Store, error)
func (s *Store) Lookup(category string) (PolicyRecord, bool, error)
func (s *Store) Upsert(in PolicyRecord) (PolicyRecord, error)
func (s *Store) List() ([]PolicyRecord, error)
func (s *Store) EnsureDataFromCorpus() error
```
*   **Logic**: `data/policies.json` = `{"policies":[...]}`、temp+rename。corpus は `corpus/policies/chunk-0000.json`。

#### [NEW] `features/policy/internal/cli/cli_test.go` / `cli.go` / `help.go`
```text
bin/policy help [topic]
bin/policy lookup  --category CAT [--root DIR]
bin/policy upsert  --category CAT --path-glob GLOB --action ask|auto_copy|skip --reason TEXT [--root DIR]
bin/policy list    [--root DIR]
bin/policy status|distill|dump|merge|pack   # 薄い成功 JSON
```
*   既定 `--root`: `<repo>/shared/kdb/policy`。Exit: 0/1/2。成功は JSON 一つ。help 英語固定見出し。

#### [NEW] `features/policy/main.go` / `go.mod`
*   module `github.com/po-ku/personal-aidev-bridge/features/policy` → `bin/policy`。

### 2. audit ストア + CLI

#### データ構造（仕様継承）

```go
package store

type AuditEvent struct {
	UUID     string `json:"uuid"`
	At       string `json:"at"`
	Branch   string `json:"branch"`
	Path     string `json:"path"`
	Category string `json:"category"`
	Decision string `json:"decision"`
	Copied   bool   `json:"copied"`
	Note     string `json:"note"`
}
```

#### [NEW] `features/audit/internal/store/store_test.go`
*   **ケース**: Append で UUID/At 発行; List 全件; List(branch) フィルタ; 追記のみ（更新 API なし）。

#### [NEW] `features/audit/internal/store/store.go`
```go
type Store struct{ Root string } // shared/kdb/audit
func Open(root string) (*Store, error)
func (s *Store) Append(ev AuditEvent) (AuditEvent, error)
func (s *Store) List(branch string) ([]AuditEvent, error)
```
*   **Logic**: `data/audit.jsonl` 1 行 1 JSON、`O_APPEND`。MVP で corpus pack しない（data のみ、gitignore）。

#### [NEW] `features/audit/internal/cli/cli_test.go` / `cli.go` / `help.go`
```text
bin/audit help [topic]
bin/audit append --branch B --path P --category C --decision D [--copied] [--note TEXT] [--root DIR]
bin/audit list   [--branch B] [--root DIR]
bin/audit status|distill|dump|merge|pack
```

#### [NEW] `features/audit/main.go` / `go.mod`
*   → `bin/audit`。

### 3. 副作用なしの検証（REQ-K2）

#### [NEW] `features/policy/internal/cli/cli_side_effect_test.go`（または store と同パッケージ）
*   一時 worktree にファイルを置き、lookup/upsert/list 実行後に worktree 内容・件数・mtime 相当が変わらないこと（audit 側も同様のケースを audit CLI テストに含める）。

### 4. corpus / registry / gitignore

#### [NEW] `shared/kdb/policy/corpus/policies/chunk-0000.json`
```json
[
  {
    "uuid": "471b9eb6-52d6-4cac-8a2d-414e73b65f4d",
    "category": "vapid_env",
    "path_glob": "tmp/vapid.env",
    "action": "ask",
    "reason": "VAPID keys; regenerating forces device re-subscribe",
    "updated_at": "2026-12-06T00:00:00Z"
  },
  {
    "uuid": "f6c1b71c-af05-48e8-a03b-54eff25b0095",
    "category": "push_subscriptions",
    "path_glob": "settings/push_subscriptions.yaml",
    "action": "ask",
    "reason": "Device push subscriptions are gitignored local state",
    "updated_at": "2026-12-06T00:00:00Z"
  },
  {
    "uuid": "f1933b9d-912e-4936-b2fc-815da3f8c4c2",
    "category": "workspaces_yaml",
    "path_glob": "settings/workspaces.yaml",
    "action": "skip",
    "reason": "Contains worktree-absolute paths; never raw-copy",
    "updated_at": "2026-12-06T00:00:00Z"
  },
  {
    "uuid": "93cf2113-1303-4334-9837-c17d916a1767",
    "category": "backlog_data",
    "path_glob": "shared/kdb/backlog/data/**",
    "action": "skip",
    "reason": "Working cache; corpus is the shared source of truth",
    "updated_at": "2026-12-06T00:00:00Z"
  }
]
```

#### [NEW] `shared/kdb/policy/corpus/manifest.json`
*   backlog 同形。`kdb: "policy"`。`content_hash` は実装時計算。

#### [NEW] `shared/kdb/audit/corpus/manifest.json`
*   空 chunks またはプレースホルダ可（audit は MVP data のみ）。`kdb: "audit"`。

#### [NEW] `shared/kdb/registry.yaml`
```yaml
version: 1
kdbs:
  - id: policy
    module_path: shared/kdb/policy
    corpus_path: shared/kdb/policy/corpus
    status_cmd: "./bin/policy status"
    distill_cmd: "./bin/policy distill"
    dump_cmd: "./bin/policy dump"
    merge_cmd: "./bin/policy merge"
    pack_cmd: "./bin/policy pack"
  - id: audit
    module_path: shared/kdb/audit
    corpus_path: shared/kdb/audit/corpus
    status_cmd: "./bin/audit status"
    distill_cmd: "./bin/audit distill"
    dump_cmd: "./bin/audit dump"
    merge_cmd: "./bin/audit merge"
    pack_cmd: "./bin/audit pack"
```

#### [MODIFY] `.gitignore`
```
# Knowledge DB working caches (corpus remains tracked)
shared/kdb/*/data/
```

### 5. 候補スキャンヘルパ（REQ-O2）

分類表（仕様と同じ）:

| Category | PathGlob |
| :--- | :--- |
| `vapid_env` | `tmp/vapid.env` |
| `push_subscriptions` | `settings/push_subscriptions.yaml` |
| `workspaces_yaml` | `settings/workspaces.yaml` |
| `backlog_data` | `shared/kdb/backlog/data/**` |
| `other_local` | フォールバック |

#### 実装方針
*   テスト容易性のため分類・列挙ロジックは Go（例: `features/scanlocal` → `bin/scan-local-assets`）。
*   仕様が指定する入口は **`scripts/utils/scan_local_assets.sh`**: repo 相対で `bin/scan-local-assets` を `exec` する薄いラッパ。

#### [NEW] `features/scanlocal/classify_test.go` / `classify.go` / `scan_test.go` / `scan.go` / `main.go`
```go
type Candidate struct {
	Path     string `json:"path"`
	Category string `json:"category"`
	Exists   bool   `json:"exists"`
}
func ClassifyPath(rel string) (category, pathGlob string)
func Scan(worktree string) ([]Candidate, error)
```
*   **Scan Logic**:
    1. 既知 PathGlob の存在チェック。
    2. `git -C worktree status --porcelain -uall` から `tmp/*`・`settings/*`・`shared/kdb/*/data/**`・`.tern/**` など候補化し Classify。
    3. JSON `{"ok":true,"candidates":[...]}` を stdout（main）。
*   **禁止**: cp、policy/audit 触らない。

#### [NEW] `scripts/utils/scan_local_assets.sh`
```bash
#!/usr/bin/env bash
set -euo pipefail
ROOT="$(git rev-parse --show-toplevel)"
exec "$ROOT/bin/scan-local-assets" "$@"
```

#### [NEW] `tests/integration/repo/scan_local_assets_test.go`
*   一時 worktree に `tmp/vapid.env` → スクリプト実行 → candidates に vapid_env。
*   実行後、worktree 外コピー無し・policy/audit data 未変更。

## Step-by-Step Implementation Guide

1. [x] **Red→Green: policy store** → CLI → `bin/policy`
2. [x] **Red→Green: audit store** → CLI → `bin/audit`
3. [x] **Corpus seed / registry / gitignore** + EnsureDataFromCorpus 確認
4. [x] **Red→Green: scanlocal + wrapper script** + repo 統合
5. [x] **副作用なしテスト**（policy/audit）
6. [x] **Verification Plan** 実行 → 総合判定を本計画末尾に記入

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   `bin/policy`・`bin/audit`・`bin/scan-local-assets` が生成されること。

2. **Integration Tests**:
   ```bash
   ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "repo" --specify "ScanLocalAssets|ModuleLayout"
   ```
   *   **Log Verification**: ScanLocalAssets PASS。ModuleLayout が新 feature で境界を破らないこと。  
   *   CLI 契約の主証拠は `features/*/internal` 単体（build.sh 内）。必要なら repo に薄いスモークを追加してよい。

3. **E2E Tests**:  
   **追加しない。** GUI 変更なし。破壊的 close は 003 / 仕様対象外。

### テスト項目設計（testing-rules §8）

#### ボトムアップ

| Step | 対象 | 試験 |
| :--- | :--- | :--- |
| C | store / ClassifyPath | feature 単体 |
| B | bin/policy・bin/audit JSON | cli_test |
| B' | scan_local_assets.sh | repo 統合 |
| A | workspace-close 呼び出し | **003** |

#### §8.3 観点

| # | 観点 | 確認 |
|---|------|------|
| 1 | 正常系 | lookup/upsert/list、append/list、scan 候補、シード展開 |
| 2 | 異常系 | 不正 action、usage |
| 3 | 外部連携 | 一時 FS、git status（scan） |
| 4 | データ一貫性 | upsert→lookup、append→list |
| 5 | 状態遷移 | ask→auto_copy upsert |
| 6 | 設定 | `--root`、2 KDB 隔離、registry |
| 7 | 副作用 | 知識 CLI / scan が cp しない |

#### §8.4 セルフレビュー

1. 網羅性: 001 の Must（U1 のスキル結線以外）をカバー。U1 は 003。  
2. 証拠: JSON フィールド・exit・隔離・副作用なし。  
3. 迂回排除: 正本パス・一時 `--root`。  
4. 依存: store→CLI→scan→003。  

### 総合判定プロセス（testing-rules §9）

成功後に §9.2 を確認し、下記テンプレを埋める。

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- 全テスト数: build unit（policy/audit/scanlocal 含む）+ repo 統合 2 件
- 成功: 全件
- 失敗: 0 件
- 事実上スキップ: 0 件

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | SKIP/TODO なし |
| 2 | 部分的なエラー | ✅ | 異常ログなし |
| 3 | 迂回処理による偽成功 | ✅ | 一時 `--root` / TempDir で正本パス検証 |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | `bin/policy`・`bin/audit`・`bin/scanlocal` を build.sh が生成 |
| 5 | テスト間の依存・順序問題 | ✅ | specify 単独でも PASS |
| 6 | カバレッジの妥当性 | ✅ | store/cli/side-effect/scan/repo を新規 |
| 7 | 外部システムの状態 | ✅ | repo カテゴリのみ（コンテナ不要） |

#### 判定理由
`./scripts/process/build.sh --skip-frontend` と `integration_test.sh --categories repo --specify ScanLocalAssets|ModuleLayout` が成功。バイナリ名は build.sh 規約どおり `bin/scanlocal`（ラッパ `scripts/utils/scan_local_assets.sh` が exec）。workspace-close 結線は 003。

## Documentation

#### [MODIFY] `.gitignore`
*   `shared/kdb/*/data/` 追加。

#### README
*   本計画では必須変更なし（再起動スクリプトは 003）。

## 継続計画について

workspace-close（仕様 000 の W1〜W8、スキル、マージ確認、再起動）は **[003-WorkspaceClose.md](003-WorkspaceClose.md)** で実装する。本計画の CLI / シード / スキャンを前提とする。
