# 002: Policy / Audit 知識DB pipeline（status・distill・pack）

> **関連**: [001-AuditAndPolicyKnowledge](001-AuditAndPolicyKnowledge.md)／ [000-PRPrepareAndWorkspaceClose](000-PRPrepareAndWorkspaceClose.md)／ [knowledge-database](../../../../../../prompts/manifest/code_content/capabilities/knowledge-database.md)／ [pre-sync-knowledge-compile](../../../../../../prompts/manifest/code_content/capabilities/pre-sync-knowledge-compile.md)  
> **親の先送り**: 正式 distill・pack・検索 UX — `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`（本仕様はその第一スライス）  
> **仮の決定**: audit pack を同 MVP に含めるか — `backlog:547a913c-a03c-4e80-b727-4e8dffa42d7f`  
> **検証根拠（平文）**: `_runs/procedures/000-Policy-Audit-WorkspaceClose.md`（2026-12-06、commit `cc39fc4` 付近）。verify-and-specify-next で build + repo 統合を再実行し 000/001 の Must を充足と判断。

## 1. 背景 (Background)

仕様 001 で `bin/policy` / `bin/audit` と corpus シード、独立スキャンヘルパは実装済み。仕様 000 の `workspace-close` もスクリプト＋スキルとして揃った。

再検証で次が分かった。

1. **Must（001 / 000）は満たしている**: build PASS、`ScanLocalAssets` / `CheckPRMerged` / `RestartRootApps` / `SkillsWorkspaceClose` / `SkillsPRPrepare` PASS。シード展開・副作用なし・registry 登録も確認した。
2. **蓄積が Git 正本に戻らない**: `policy upsert` は `shared/kdb/policy/data/`（gitignore）だけを更新する。`status|distill|dump|merge|pack` は成功 JSON の **stub** のまま。
3. **pre-sync / systematize が効かない**: `tt kdb-track status-all` では policy/audit に `dirty` が乗らず、`stub:true` だけが見える。upsert 後も「退避不要」と誤認しうる。判断の再利用（マシン間・worktree 間）という 001 の目的が、運用フロー上は未達。
4. **検索 UX・保持期間・厚い distill（audit→policy 自動生成）** は引き続き大きい。本仕様はそれらをやらず、**status の dirty 契約と data→corpus の薄い退避**に絞る。

本仕様は「直し」ではなく、001 が明示先送りした pipeline の **次に実装すべき第一スライス**である。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

#### status（dirty 契約）

- **REQ-ST1: `bin/policy status` が実 dirty を返す**
  - stdout の JSON 一つ。少なくとも `ok`（bool）と `dirty`（bool）をトップレベルに持つ（`tt kdb-track status-all` が読める形。実装は既存 backlog status の慣習に合わせる）。
  - `dirty=true` の条件（いずれも満たせば dirty）:
    1. `data/policies.json` の正規化内容が corpus chunks の集合と一致しない
    2. data が欠落／空で、corpus にシードがある（未展開は dirty としないでもよいが、展開後に upsert した結果が corpus と違う場合は dirty）
  - stub フィールド（`stub:true`）を成功時に出さない。

- **REQ-ST2: `bin/audit status` が実 dirty を返す**
  - 同様に `ok` / `dirty`。
  - MVP の dirty 定義（仮・`backlog:547a913c-a03c-4e80-b727-4e8dffa42d7f`）:
    - `data/audit.jsonl` が存在し非空で、corpus に対応チャンクが無い／内容ハッシュが一致しない → dirty
    - data が空かつ corpus chunks 空 → dirty=false

#### distill / pack（薄い退避）

- **REQ-DP1: `bin/policy distill` → data を corpus 形へ写す**
  - `data/policies.json` の policies 配列を `corpus/policies/chunk-*.json` に書き出す（チャンク分割規則は backlog corpus に倣うか、件数少なければ単一 chunk-0000 でよい）。
  - 既存シード UUID を壊さない（同 category は data 側 UUID を正とする）。
  - 成功 JSON: `ok:true`。失敗は `ok:false` と非 0。

- **REQ-DP2: `bin/policy pack` → manifest を更新する**
  - `corpus/manifest.json` の `content_hash` / chunks[].sha256 / count / generated_at を実計算で更新する。
  - distill 後に pack、または distill が pack 相当を内包してもよいが、registry の `pack_cmd` は成功し、再実行で idempotent であること。

- **REQ-DP3: `bin/audit distill` / `pack`（薄い）**
  - 仮決定 B（同 MVP に含める）: `data/audit.jsonl` を corpus 配下の追記可能なチャンク（例: `corpus/events/chunk-NNNN.json` の配列、または行指向の合意形）へ写し、manifest を更新する。
  - 確定が A/C に変わったら本 REQ を Nice または対象外へ落とす（`backlog:547a913c-a03c-4e80-b727-4e8dffa42d7f`）。

#### systematize / pre-sync 接続

- **REQ-SY1: `tt kdb-track status-all` で policy（と audit）の dirty が見える**
  - upsert のみ行った一時 root（またはテスト用 `--root`）で dirty=true になること。
  - distill+pack 後は dirty=false（同一内容比較）。

- **REQ-SY2: `tt kdb-track systematize --id policy`（および audit）が stub ではなく実退避する**
  - registry の distill_cmd / pack_cmd 経由で corpus が更新されること。
  - 本仕様は `tt` 本体への新サブコマンドを追加しない（既存 kdb-track のみ）。

#### 非目標の維持

- **REQ-NG1: 知識 CLI にクローズ実行を足さない**（001 REQ-K2 継続）
- **REQ-NG2: audit→policy の自動 distill（学習）はしない**（7ea47bfe の残り）
- **REQ-NG3: 検索 UX・保持期間ポリシーはしない**（同上）

### 2.2 任意要件 (Nice to Have)

- **REQ-O1: `dump` / `merge` の最小実体**
  - dump が corpus または data の JSON を stdout に出せる。merge は衝突時に category 単位で新しい updated_at を採る、程度でよい。
- **REQ-O2: workspace-close スキルに「upsert 後、必要なら systematize を促す」一文**
  - 本仕様の主対象は CLI。スキル追記は任意。

### 2.3 制約・対象外

- workspace-close の手順変更（マージ確認・cp・restart・`tt close`）は対象外（000 済み）。
- 破壊的な実 `tt close` の CI 必須化は対象外。
- フルテキスト検索 UI、保持期間の自動削除は対象外。
- `tt policy` / `tt audit` 新サブコマンドは対象外。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart TB
  upsert["bin/policy upsert → data/"] --> status["bin/policy status dirty=true"]
  status --> distill["bin/policy distill → corpus/policies/"]
  distill --> pack["bin/policy pack → manifest"]
  pack --> clean["status dirty=false"]
  track["tt kdb-track systematize --id policy"] --> distill
```

### 3.1 コンポーネント

| 要素 | 変更 |
| --- | --- |
| `features/policy/internal/store` | ハッシュ比較・corpus 書き出し・manifest 更新 |
| `features/policy/internal/cli` | status/distill/pack を stub から実処理へ |
| `features/audit/...` | 同上（仮決定 B） |
| 単体・repo 統合 | dirty の真偽、distill 前後の corpus diff、`tt kdb-track` スモーク（可能なら） |

### 3.2 設計上の決定（本仕様で確定／仮）

1. 001 のレコード形・バイナリ分離は維持する。
2. pipeline の第一優先は **policy の dirty→distill→pack**（判断の再利用）。
3. audit pack は仮に同 MVP（B）。覆すなら `backlog:547a913c-a03c-4e80-b727-4e8dffa42d7f` を決着してから計画を狭める。
4. 自動「audit から policy を生成」はしない。
5. content_hash はチャンク内容の SHA-256 に基づく実値（placeholder 禁止）。

### 3.3 001 / 000 との関係

- 001 の Must は完了済み。本仕様は 001 §2.3 先送りの切り出し。
- 000 の workspace-close は利用側のまま。本仕様完了後、close 中の upsert が pre-sync で corpus 化できるようになる。

---

## 4. 検証シナリオ (Verification Scenarios)

1. 一時 `--root` に corpus シードだけを置き `policy lookup` → data 展開。この時点で status の dirty は false（または「展開のみ」で false）でもよい。
2. `policy upsert` で `vapid_env` を `auto_copy` に変更 → `policy status` が `dirty=true`。
3. `policy distill` → corpus chunk 内の action が `auto_copy`。`policy pack` → manifest の sha256 が実値。
4. 再度 `policy status` → `dirty=false`。
5. 別の一時 root に更新後 corpus だけをコピー → lookup で `auto_copy` が読める（再利用）。
6. audit: 一時 root で append 数件 → status dirty=true → distill/pack → dirty=false（仮決定 B の場合）。
7. `tt kdb-track status-all`（リポジトリの registry）で、意図的に data を corpus からずらしたとき policy の dirty が true になる（または同等のテストダブル）。
8. 知識 CLI 実行後も worktree への `cp` や `tt close` が走らない（001 REQ-K2 回帰）。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
| --- | --- |
| REQ-ST1 / ST2 | `features/policy`・`features/audit` 単体: dirty 真偽テーブル |
| REQ-DP1 / DP2 / DP3 | distill/pack 前後のファイル内容・manifest ハッシュ単体 |
| REQ-SY1 / SY2 | repo 統合または CLI 結合: upsert→status→distill→pack→status。可能なら `tt kdb-track systematize --id policy` を一時 registry で |
| REQ-NG1 | 副作用なしテストの回帰 |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. 知識 pipeline と既存回帰:
   `scripts/process/integration_test.sh --categories "repo" --specify "Policy|Audit|ScanLocalAssets|SkillsWorkspaceClose|Kdb|Status"`

3. agentd/web/e2e は本仕様で必須としない（本体を触らない前提）。

---

## 6. 決定事項（決着）

| 項目 | 決定 |
| --- | --- |
| 種別 | 次仕様（001 先送りの第一スライス）。000/001 Must の欠陥修正ではない |
| 範囲 | policy/audit の status・distill・pack の薄い実体化 |
| やらない | 検索 UX、保持期間、audit→policy 自動生成、tt 新サブコマンド、close 手順の再設計 |
| audit pack | 仮に Must（B）— `backlog:547a913c-a03c-4e80-b727-4e8dffa42d7f` |
| 親 backlog | `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931` は検索 UX 等の残りとして継続 |

## 7. 検証サマリ（verify-and-specify-next）

| 仕様要件群 | 判定 | 根拠 |
| --- | --- | --- |
| 000 C/P/W Must（実装済み分） | 満たしている | build + repo 指定テスト PASS、manifest/スクリプト実在 |
| 001 K/P/A/S/O/U Must | 満たしている | 同上＋シード lookup・registry list |
| 001 distill/pack 先送り | 未実装（想定どおり） | status stub、upsert が corpus に戻らない → **本 idea の対象** |
| 実 tt close / 実 PR マージ E2E | 判断しない（仕様どおり CI 外） | 手動破壊試験は未実施 |
