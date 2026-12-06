# 004: Policy / Audit dump・merge と workspace-close の systematize 接続

> **関連**: [002-PolicyAuditKdbPipeline](002-PolicyAuditKdbPipeline.md)／ [000-PRPrepareAndWorkspaceClose](000-PRPrepareAndWorkspaceClose.md)／ [001-AuditAndPolicyKnowledge](001-AuditAndPolicyKnowledge.md)／ [knowledge-database](../../../../../../prompts/manifest/code_content/capabilities/knowledge-database.md)／ [systematize-knowledge-database](../../../../../../prompts/manifest/code_content/capabilities/systematize-knowledge-database.md)／ [pre-sync-knowledge-compile](../../../../../../prompts/manifest/code_content/capabilities/pre-sync-knowledge-compile.md)  
> **親の先送り**: `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`（本仕様は dump/merge＋close 接続のスライス。検索 UX・保持期間・audit→policy 自動生成は残す）  
> **仮の決定**: Distill 契約の扱い — `backlog:8d12ec85-a4a9-448d-a770-23502a440ce1`  
> **仮の決定**: close 後 corpus の main コミット — `backlog:0967f299-33d3-4146-93c1-250d3b3e7fa9`  
> **決着済み**: audit pack 同梱 B — `backlog:547a913c-a03c-4e80-b727-4e8dffa42d7f`  
> **検証根拠（平文）**: verify-and-specify-next（2026-12-06）。`scripts/process/build.sh --skip-frontend` PASS。repo 統合 `PolicyAuditPipeline|ScanLocalAssets|SkillsWorkspaceClose|ModuleLayout` PASS。一時 root で `tt kdb-track systematize --id policy` → dirty=false、corpus 再利用 lookup、`dump` は依然 `stub:true`。workspace-close スキルに systematize / corpus commit の手順なし。

## 1. 背景 (Background)

仕様 002（計画 004）で `bin/policy` / `bin/audit` の `status` / `distill` / `pack` は実体化し、`tt kdb-track status-all` の dirty と systematize 経由の退避（distill→…→pack）で dirty→clean まで通ることを再検証した。

残る運用ギャップは次のとおり。

1. **`dump` / `merge` が stub**: `tt kdb-track systematize` は distill → dump → merge → pack を呼ぶが、policy/audit の dump/merge は `{"ok":true,"stub":true}` のまま。チェーンは落ちないが、tmp への現状ダンプと data への単純マージという knowledge-database の退避契約は未実装。
2. **workspace-close が知識を Git 正本へ戻さない**: スキルは root(main) で upsert / append するが、その後の systematize も corpus commit も指示しない。判断・監査が `data/`（gitignore）だけに残り、worktree 破棄後も共有されない／pre-sync で dirty として残る。
3. **検索 UX・保持期間・audit→policy 自動生成** は引き続き大きい。本仕様では扱わない（親 backlog に残す）。

本仕様は 002 Must の欠陥修正ではなく、002 Nice（O1/O2）と運用接続を切る **次スライス**である。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

#### dump / merge

- **REQ-DM1: `bin/policy dump` が data を tmp へ出す**
  - 成功時 `ok:true`。`stub` フィールドを成功時に出さない。
  - 書き出し先は knowledge-database 慣習に合わせ `tmp/kdb/policy/` 配下（例: `policies.json` または同等の単一 JSON）。パスは成功 JSON の `data.path`（または同等）で返す。
  - data が空／未展開でも成功してよい（空配列）。読み取り失敗は `ok:false` と非 0。

- **REQ-DM2: `bin/policy merge` が tmp を data へ単純マージする**
  - tmp の dump 成果を `data/policies.json` へ取り込む。キーは `category`（同一 category は UUID を維持し、新しい `updated_at` 側を採る、または dump 側を正とする規則を実装で一つに固定しテストする）。
  - 成功時 `ok:true`、stub なし。

- **REQ-DM3: `bin/audit dump` / `merge`**
  - dump: `data/audit.jsonl` のイベントを `tmp/kdb/audit/` 配下へ（配列 JSON または jsonl。実装で固定）。
  - merge: tmp を data へ追記マージ。同一 `uuid` は重複させない（先勝ちまたは後勝ちを一つに固定）。
  - 成功時 stub なし。

- **REQ-DM4: Distill / Pack 契約（仮・B）**
  - 本スライスでは **Distill の corpus 直書きを維持**する（`backlog:8d12ec85-a4a9-448d-a770-23502a440ce1` 仮採用 B）。
  - Pack は 002 どおり corpus chunk から manifest を更新する。
  - dump/merge は systematize チェーンと data/tmp 往復のために実体化する。A（Distill を data のみへ再配線）へ覆す場合は本 REQ と検証を更新する。

#### workspace-close 接続

- **REQ-CL1: upsert / append のあと dirty なら systematize する**
  - `workspace-close` スキル（manifest 正本）のスキャン・取り込み手順の後に、`bin/policy status` / `bin/audit status`（または `tt kdb-track status-all`）で dirty を見る。
  - dirty な id について `tt kdb-track systematize --id policy` / `--id audit` を実行する。
  - systematize 失敗時は **restart / `tt close` に進まない**。

- **REQ-CL2: corpus が変わったら main で commit する（仮・A）**
  - systematize 後、当該 `corpus_path` に差分があれば root(main) で `git add` し、知識用の簡潔なメッセージで commit する（`backlog:0967f299-33d3-4146-93c1-250d3b3e7fa9` 仮採用 A）。
  - **push は Must にしない**（ユーザー指示または既存 pre-sync / PR フローに任せる）。
  - コミット対象は knowledge corpus（と必要な registry 追跡ファイル）に限り、無関係な dirty 作業ツリーを巻き込まない。

- **REQ-CL3: 破壊的 close の条件は維持**
  - 000 どおり、マージ確認・pull・restart 成功後のみ `tt close`。知識退避の失敗で close しない。

#### 非目標の維持

- **REQ-NG1: 検索 UX・保持期間・audit→policy 自動学習はしない**（親 backlog 残り）
- **REQ-NG2: `tt` 新サブコマンドは追加しない**
- **REQ-NG3: unpack / restore の本格実装は Must にしない**（Nice 可）

### 2.2 任意要件 (Nice to Have)

- **REQ-O1: unpack / restore の最小**
  - corpus → data の復元口。cold start や別マシン検証用。
- **REQ-O2: dump 内容の `policy help dump` / `audit help dump` トピック**
- **REQ-O3: close スキルに「pre-sync 前に knowledge dirty を残さない」一文の相互参照**

### 2.3 制約・対象外

- フルテキスト検索 UI、埋め込み検索、保持期間の自動削除は対象外。
- Slack / web Push の変更は対象外（003 済み）。
- Distill を data のみへ再配線する大きなリファクタは、仮決定が A に変わったときだけ本仕様を改訂して扱う。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart TB
  close["workspace-close Step4\nupsert / append"] --> dirty{"status dirty?"}
  dirty -->|yes| sys["tt kdb-track systematize --id …\ndistill→dump→merge→pack"]
  sys --> commit["git add corpus + commit on main"]
  commit --> restart["restart_root_apps"]
  dirty -->|no| restart
  restart --> ttclose["tt close"]
```

### 3.1 コンポーネント

| 要素 | 変更 |
| --- | --- |
| `features/policy/internal/store` + CLI | dump / merge 実体。`--root` 継続 |
| `features/audit/internal/store` + CLI | 同上 |
| `prompts/manifest/.../workspace-close` | Step4 後に status → systematize →（差分あれば）commit |
| 単体・repo 統合 | dump/merge 往復、systematize チェーンに stub が残らないこと、スキル文言または同等の手順試験 |

### 3.2 設計上の決定（本仕様で確定／仮）

1. 002 の status/distill/pack と dirty 契約は維持する。
2. dump/merge は backlog 組み込み KDB の形（tmp 配下・成功 JSON）に寄せる。
3. Distill→corpus 直書きは仮に維持（`backlog:8d12ec85-a4a9-448d-a770-23502a440ce1`）。
4. close は dirty 時 systematize + corpus commit まで（push は任意）（`backlog:0967f299-33d3-4146-93c1-250d3b3e7fa9`）。
5. 検索 UX 等は親 backlog に残す。

---

## 4. 検証シナリオ (Verification Scenarios)

1. 一時 `--root` で policy upsert → `dump` → tmp に policies が出る → data を消してから `merge` → lookup で同じ category/action/uuid。
2. audit: append → dump → data を空にして merge → list で同一 uuid が 1 件。
3. upsert 後 `tt kdb-track systematize --id policy`（一時 registry で dump/merge/pack を実バイナリに向ける）→ 成功 JSON に stub が無く、status dirty=false。
4. dump/merge 成功 JSON に `stub` キーが無い。
5. workspace-close スキル（または展開後の同等テキスト）に、dirty 時の systematize と corpus commit の手順がある。
6. 知識 CLI 実行が worktree への勝手な `cp` や `tt close` を起こさない（001/002 回帰）。
7. （手動・任意）root で upsert → systematize → `git status` で corpus が staged/committed 対象になることを確認（破壊的 close は CI 必須にしない）。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
| --- | --- |
| REQ-DM1〜3 | policy/audit 単体・CLI: dump ファイル存在、merge 往復、uuid/category 規則 |
| REQ-DM4 | systematize 相当の distill→dump→merge→pack 結合（一時 registry）で dirty→clean、stub なし |
| REQ-CL1 / CL2 | スキル正本の文言試験（repo）＋可能ならスクリプト化した手順のドライラン（`tt close` は呼ばない） |
| REQ-NG* | 検索コマンド新設が無いこと、副作用なし回帰 |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. 知識と close スキル回帰:
   `scripts/process/integration_test.sh --categories "repo" --specify "PolicyAudit|Dump|Merge|SkillsWorkspaceClose|ScanLocalAssets|ModuleLayout"`

3. web/e2e は本仕様で必須としない（本体 GUI を触らない前提）。

---

## 6. 決定事項（決着）

| 項目 | 決定 |
| --- | --- |
| 種別 | 次仕様（002 充足後の運用・退避完結スライス）。002 Must の欠陥修正ではない |
| 範囲 | policy/audit の dump・merge 実体化、workspace-close の systematize＋corpus commit |
| やらない | 検索 UX、保持期間、audit→policy 自動生成、tt 新サブコマンド、unpack/restore の Must 化、Distill 再配線（仮が A になるまで） |
| Distill 契約 | 仮に corpus 直書き維持 — `backlog:8d12ec85-a4a9-448d-a770-23502a440ce1` |
| close と commit | 仮に systematize＋commit Must、push 任意 — `backlog:0967f299-33d3-4146-93c1-250d3b3e7fa9` |
| 親 backlog | `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931` は検索 UX 等の残りとして継続 |

## 7. 検証サマリ（verify-and-specify-next）

| 仕様要件群 | 判定 | 根拠 |
| --- | --- | --- |
| 002 ST/DP/SY/NG Must | 満たしている | build + repo PolicyAuditPipeline PASS。手動 systematize で dirty→clean、corpus 再利用 lookup PASS |
| 002 O1 dump/merge | 未実装（想定どおり Nice） | `policy dump` が `stub:true` → **本 idea の REQ-DM*** |
| 002 O2 / close 接続 | 未実装 | workspace-close に systematize/commit 無し → **REQ-CL*** |
| 検索 UX・保持・自動学習 | 未実装（先送り継続） | 親 backlog。本仕様の対象外 |
| 003 Slack Must | 満たしている（本検証の主対象外） | plan 005 総合判定済み。本仕様では触らない |
