# 004-PolicyAuditKdbPipeline

> **Source Specification**: [002-PolicyAuditKdbPipeline.md](../ideas/002-PolicyAuditKdbPipeline.md)  
> **前提**: [002-AuditAndPolicyKnowledge.md](002-AuditAndPolicyKnowledge.md)（lookup/upsert/append と stub pipeline）  
> **親 backlog**: `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`（本計画はその第一スライス）  
> **仮決定**: audit pack 同梱 — `backlog:547a913c-a03c-4e80-b727-4e8dffa42d7f`（選択肢 B で進む）

## Goal Description

`bin/policy` / `bin/audit` の `status` / `distill` / `pack` を stub から実処理に置き換え、`data/` への upsert・append を corpus へ退避できるようにする。`tt kdb-track status-all` / `systematize` が dirty を検知し実退避できる状態にする。検索 UX・audit→policy 自動学習・tt 新サブコマンドは対象外。

## User Review Required

None.（audit pack 同梱は仕様の仮決定 B / `backlog:547a913c-a03c-4e80-b727-4e8dffa42d7f` のまま進む。覆す場合は実装開始前に指示。）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-ST1: policy status dirty | `features/policy/internal/store` Status + CLI |
| REQ-ST2: audit status dirty | `features/audit/internal/store` Status + CLI |
| REQ-DP1: policy distill | store Distill → `corpus/policies/chunk-*.json` |
| REQ-DP2: policy pack | store Pack → `corpus/manifest.json` 実ハッシュ |
| REQ-DP3: audit distill/pack | audit store Distill/Pack（仮決定 B） |
| REQ-SY1: status-all で dirty | status JSON トップレベル `dirty`（kdb-track が読む） |
| REQ-SY2: systematize 実退避 | registry の distill_cmd/pack_cmd が実処理。repo 統合で確認 |
| REQ-NG1〜3 | クローズ実行・自動学習・検索 UX を追加しない。副作用テスト回帰 |
| REQ-O1 dump/merge | Nice: 本計画では薄い成功 JSON のまま可（Must 外）。余力あれば最小 dump |
| REQ-O2 スキル一文 | Nice: 本計画では触らない |

## Proposed Changes

依存関係順・テスト先行（TDD）。`_test.go` を実装より先に記述する。

### 1. policy store: Status / Distill / Pack

#### データ・契約（仕様継承・具体化）

status 成功 JSON（`tt kdb-track` がトップレベル `dirty` を読むことをプローブ済み）:

```json
{
  "ok": true,
  "dirty": true,
  "data": {
    "dirty": true,
    "corpus_hash": "<sha256>",
    "data_hash": "<sha256>",
    "reasons": ["data content differs from corpus"]
  }
}
```

dirty 判定（確定）:

1. corpus chunks を読み正規化した policies 集合の canonical JSON の SHA-256 を `corpus_hash` とする。
2. `data/policies.json` が無い、または `policies` が空で、かつ corpus も空 → `dirty=false`。
3. data が無い／空で corpus にシードがある → **EnsureDataFromCorpus 相当の展開前は dirty=false**（未展開は「未使用」。lookup/list/upsert が Ensure した後に比較する）。`status` 自体は Ensure せず、存在する data と corpus だけ比較する。
4. data が存在し、正規化ハッシュが corpus と異なる → `dirty=true`、reason `data content differs from corpus`。
5. 成功時に `stub` フィールドを出さない。

canonical 正規化:

- policies を `category` 昇順でソート。
- 各レコードは既存 JSON タグどおり。空白差を避けるため `json.Marshal` の安定出力（ソート済みスライス）をハッシュする。

#### [NEW] `features/policy/internal/store/pipeline_test.go`（先に書く）

*   **ケース**:
    1. corpus シードのみ・data 無し → Status dirty=false
    2. Ensure + Upsert(action 変更) → Status dirty=true、reasons 非空
    3. Distill → chunk-0000 の該当 category が新 action；UUID 維持
    4. Pack → manifest.content_hash / chunks[0].sha256 が実 hex（`placeholder` でない）、count 一致
    5. Distill+Pack 後 Status dirty=false
    6. Distill を二回 → idempotent（内容同）

#### [MODIFY] `features/policy/internal/store/store.go`

```go
type StatusInfo struct {
	Dirty      bool
	CorpusHash string
	DataHash   string
	Reasons    []string
}

func (s *Store) Status() (StatusInfo, error)
func (s *Store) Distill() error // data → corpus/policies/chunk-0000.json（件数≤chunk_size なら単一）
func (s *Store) Pack() error    // manifest 更新
```

*   **Logic**:
    *   `loadCorpusPolicies()`: 既存 Glob と同様に chunk 配列を結合。
    *   `canonicalHash(list []PolicyRecord) string`
    *   Distill: data が空なら error（business）。あれば category ソートして `corpus/policies/chunk-0000.json` に配列として書き出し（temp+rename）。他の旧 chunk があれば削除または単一 chunk 方針をコメントで固定（MVP: 常に chunk-0000 のみ残す）。
    *   Pack: chunk ファイルを読み sha256・count を埋め、`kdb:"policy"`、`format_version:1`、`chunk_size:100`、`generated_at` RFC3339 UTC、`content_hash` = 全 chunk sha をソート連結して再ハッシュ、または単一 chunk ならその sha（実装で一つに固定しテストで固定）。

#### [MODIFY] `features/policy/internal/cli/cli.go` / `cli_test.go` / `help.go`

*   `status` / `distill` / `pack` の stub 分岐をやめ、store を呼ぶ。
*   `--root` 対応（既存 openStore）。
*   status 成功: 上記 JSON。distill/pack 成功: `{"ok":true,"command":"distill"}` 等。
*   **テスト**: upsert→status dirty→distill→pack→status clean の CLI ラウンドトリップ。副作用なし回帰は維持。

### 2. audit store: Status / Distill / Pack（仮決定 B）

#### 形（具体化）

*   data: 既存 `data/audit.jsonl`（1 行 1 JSON）。
*   corpus: `corpus/events/chunk-0000.json` = `AuditEvent` の JSON 配列。
*   manifest: `kdb:"audit"`、chunks kind=`events`。

dirty:

1. data が無い／空行のみ、かつ corpus chunks 空 → dirty=false
2. data 非空で corpus 空、または正規化ハッシュ不一致 → dirty=true

正規化: イベントを `uuid` 昇順ソートして Marshal → SHA-256。

#### [NEW] `features/audit/internal/store/pipeline_test.go`

*   Append 後 dirty=true → Distill+Pack → dirty=false → 新 root に corpus だけコピーして List 相当の読み戻し（または Distill 後に data を消して corpus から復元する Restore は Must 外。読み戻しは chunk を直接 Unmarshal で検証で可）。

#### [MODIFY] `features/audit/internal/store/store.go` / CLI

```go
func (s *Store) Status() (StatusInfo, error)
func (s *Store) Distill() error
func (s *Store) Pack() error
```

*   Distill: jsonl 全件を配列化し `corpus/events/chunk-0000.json` へ。
*   CLI status/distill/pack を実体化（policy と同 JSON 契約）。

### 3. repo 統合（systematize 接続）

#### [NEW] `tests/integration/repo/policy_audit_pipeline_test.go`

*   **TestPolicyAuditPipelineDirtyAndDistill**:
    1. 一時 dir に policy corpus シードをコピー。
    2. `bin/policy upsert --root …` で action 変更。
    3. `bin/policy status --root …` → dirty=true（トップレベル）。
    4. `bin/policy distill` + `pack` → dirty=false、manifest に placeholder 無し。
    5. audit も一時 root で append→status→distill→pack。
*   **TestPolicyStatusDirtyVisibleToKdbTrack**（任意だが推奨）:
    *   一時 registry YAML で `status_cmd` を `bin/policy status --root <tmp>` に向け、`tt kdb-track status-all --registry …` の当該 entry が `dirty:true` であること。
    *   `tt` が PATH に無ければ `t.Skip` ではなく、リポジトリ前提で失敗させる（本環境は tt あり）。ただし CI に tt が無い場合は build tag または実行前チェックで Skip し、Verification に明記 — **本リポジトリの repo 試験は tt 利用可を前提**とし、無ければ Fail で気づく。

### 4. dump / merge

*   Must 外。既存 stub のまま残してよい。計画の Verification では触らない。

## Step-by-Step Implementation Guide

1. [x] **Red→Green: policy Status/Distill/Pack**（`pipeline_test.go` → store → CLI）
2. [x] **Red→Green: audit Status/Distill/Pack**（同上）
3. [x] **repo 統合** `policy_audit_pipeline_test.go`（＋可能なら kdb-track）
4. [x] **副作用なし・既存 CLI 回帰**を確認
5. [x] **Verification Plan** 実行 → 総合判定を本計画末尾に記入

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   policy/audit の pipeline 単体が PASS。stub 成功パスが status/distill/pack から消えていること。

2. **Integration Tests**:
   ```bash
   ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "repo" --specify "PolicyAuditPipeline|ScanLocalAssets|SkillsWorkspaceClose|ModuleLayout"
   ```
   *   **Log Verification**:
       *   PolicyAuditPipeline: dirty true→false、manifest 実ハッシュ
       *   既存 ScanLocalAssets / SkillsWorkspaceClose / ModuleLayout 回帰

3. **E2E Tests**:  
   **追加しない。** GUI なし。破壊的 close なし。pipeline は feature 単体＋repo 統合で足りる。

### テスト項目設計（testing-rules §8）

#### ボトムアップ

| Step | 対象 | 試験 |
| :--- | :--- | :--- |
| C | Status/Distill/Pack store | feature 単体 |
| B | CLI JSON・exit | cli_test |
| B' | bin + 一時 FS | repo PolicyAuditPipeline |
| A | kdb-track dirty（任意必須寄り） | repo（tt） |

#### §8.3 観点

| # | 観点 | 確認 |
|---|------|------|
| 1 | 正常系 | upsert→dirty→distill→pack→clean |
| 2 | 異常系 | data 空で distill → 非 0 |
| 3 | 外部連携 | tt kdb-track（registry 一時） |
| 4 | データ一貫性 | UUID 維持、manifest count |
| 5 | 状態遷移 | ask→auto_copy が corpus に残る |
| 6 | 設定 | `--root`、2 KDB 隔離 |
| 7 | 副作用 | cp / tt close しない |

#### §8.4 セルフレビュー

1. 網羅性: 002 の Must（ST/DP/SY/NG）をカバー。O1/O2 は先送り可。  
2. 証拠: dirty フィールド・manifest hex・idempotent。  
3. 迂回排除: 一時 `--root`、placeholder 禁止アサーション。  
4. 依存: store→CLI→repo→（kdb-track）。  

### 総合判定プロセス（testing-rules §9）

成功後に §9.2 を確認し、下記を埋める。

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- 全テスト数: build unit（policy/audit pipeline・CLI 含む）+ repo 指定 5 件（PolicyAuditPipeline×2 / ScanLocalAssets / SkillsWorkspaceClose / ModuleLayout）
- 成功: 上記すべて
- 失敗: 0 件
- 事実上スキップ: 0 件（`t.Skip` なし。`tt` 欠如時は Fail）

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | Skip なし。kdb-track 試験は tt 必須で Fail |
| 2 | 部分的なエラー | ✅ | ビルド・統合ログに ERROR/panic なし |
| 3 | 迂回処理による偽成功 | ✅ | status/distill/pack から stub 除去。manifest に placeholder 禁止アサート |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | `--root` 一時 FS と一時 registry で bin/policy・tt kdb-track を直接実行 |
| 5 | テスト間の依存・順序問題 | ✅ | 一時 dir 隔離。pipeline 単体は Parallel |
| 6 | カバレッジの妥当性 | ✅ | ST/DP/SY/NG を store→CLI→repo→kdb-track でカバー。O1/O2 は計画どおり先送り |
| 7 | 外部システムの状態 | ✅ | ローカル FS + ビルド済み bin + tt。Docker/env 不要 |

#### 判定理由
`./scripts/process/build.sh --skip-frontend` と Verification 指定の repo 統合がすべて成功。upsert/append → dirty → distill+pack → clean、manifest 実ハッシュ、`tt kdb-track status-all` の dirty 伝播を一時 root で確認済み。副作用なし回帰（ScanLocalAssets / SkillsWorkspaceClose / ModuleLayout）も通過。

## Documentation

*   仕様 002 / 本計画以外の README 必須変更なし。
*   Nice REQ-O2（workspace-close 一文）は本計画に含めない。

## 継続計画について

*   検索 UX・保持期間・audit→policy 自動生成は `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931` に残す。
*   audit pack を外す決定が出たら REQ-DP3 を落とす追計画を出す。
