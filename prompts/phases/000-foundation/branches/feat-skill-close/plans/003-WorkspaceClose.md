# 003-WorkspaceClose

> **Source Specification**: [000-PRPrepareAndWorkspaceClose.md](../ideas/000-PRPrepareAndWorkspaceClose.md)（workspace-close 半面）  
> **前提**: [002-AuditAndPolicyKnowledge.md](002-AuditAndPolicyKnowledge.md)（`bin/policy` / `bin/audit` / `scan_local_assets.sh`）  
> **知識詳細**: [001-AuditAndPolicyKnowledge.md](../ideas/001-AuditAndPolicyKnowledge.md)  
> **本計画の範囲**: マージ確認・pull・取り込みオーケストレーション（スキル）・再起動・`tt close`。知識ストア本体は 002。  
> **旧計画**: [001-WorkspaceClose.md](001-WorkspaceClose.md)（`ws-close` 専用前提）は本計画で置き換え。

## Goal Description

マージ後の WS クローズ手順を capability `workspace-close` として固定する。候補列挙は `scan_local_assets.sh`、判断は `bin/policy`、事実記録は `bin/audit` を呼び、取り込み後に `restart_root_apps.sh`、成功時のみ `tt close` する。`tt` 新サブコマンドは追加しない。

## User Review Required

None.（命名・シード・スキャンは仕様 001 で決着。本計画はオーケストレーションのみ。）

## Requirement Traceability

| Requirement (from Spec 000) | Implementation Point |
| :--- | :--- |
| REQ-C1: `workspace-close` スキル | `prompts/manifest/.../workspace-close.md` + `tt prompt update` |
| REQ-C2: tt 新サブコマンドなし | スキルは既存 `tt close` と 002 の bin/スクリプトのみ呼ぶ |
| REQ-W1: root 実行、未指定は確認 | スキル Logic |
| REQ-W2: 未マージは失敗終了 | `scripts/utils/check_pr_merged.sh` + repo 統合 |
| REQ-W3: root main pull | スキル Logic |
| REQ-W4: スキャン・確認・copy・policy/audit | スキル + 002 の CLI/ヘルパ呼び出し |
| REQ-W5/W6: キー・置き場 | **002 / 仕様 001**（本計画は呼ぶだけ） |
| REQ-W7: 再起動スクリプト | `scripts/utils/restart_root_apps.sh` |
| REQ-W8: `tt close` | スキル（静的検査。実 close は CI 必須外） |
| REQ-O2（000）: シード/スキャンを呼ぶ | スキルが `scan_local_assets.sh`・`bin/policy` を使用 |
| REQ-P* / pr-prepare / REQ-O1(000) | **対象外**（000-PRPrepare 済み） |

## Proposed Changes

依存関係順・テスト先行。知識 CLI の実装は 002。本計画はスクリプトとスキル。

### 1. マージ確認（REQ-W2）

#### [NEW] `tests/integration/repo/check_pr_merged_test.go`
*   **ケース**:
    1. 偽 `gh` が MERGED → exit 0、`ok:true`
    2. OPEN → exit 1、`ok:false`
    3. 引数なし → exit 2
*   **Logic**: `GH_BIN` でスタブを注入。`PATH` 先頭に一時 dir。

#### [NEW] `scripts/utils/check_pr_merged.sh`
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
*   強制 close フラグは設けない。

### 2. 再起動（REQ-W7）

#### [NEW] `tests/integration/repo/restart_root_apps_test.go`
*   **ケース**:
    1. `--dry-run` → exit 0、stop/start 予定を表示
    2. 偽 `bin/agentd` / `bin/web` で本実行 → `tmp/agentd.pid` / `tmp/web.pid` 更新
    3. `tmp/vapid.env` があるとき web 起動前に source（スタブが env 有無を記録）
    4. 起動失敗 → 非 0
*   **Logic**: `ROOT` 環境変数で一時ルートを渡す。

#### [NEW] `scripts/utils/restart_root_apps.sh`
*   **Logic**:
    1. `ROOT=${ROOT:-$(git rev-parse --show-toplevel)}`
    2. `--dry-run` なら予定表示して 0
    3. Stop: `tmp/agentd.pid` / `tmp/web.pid` があれば kill（死んでいれば継続）
    4. Start agentd: `bin/agentd -config` は `tmp/agentd.yaml` 優先、無ければ `settings/agentd.yaml`。pid→`tmp/agentd.pid`、log→`tmp/agentd.log`
    5. Start web: `tmp/vapid.env` / `tmp/web.env` があれば source。config は `tmp/web.yaml` 優先、無ければ `settings/web.yaml`。pid→`tmp/web.pid`
    6. pid 生存確認。失敗時 exit 1（スキルは close しない）

### 3. workspace-close スキル

#### [NEW] `tests/integration/repo/skills_workspace_close_test.go`（先に書く）
*   **ケース**:
    1. `prompts/manifest/code_content/capabilities/workspace-close.md` 存在、`kind: capability`、`id: workspace-close`
    2. 本文に `check_pr_merged.sh`・`restart_root_apps.sh`・`scan_local_assets.sh`・`bin/policy`・`bin/audit`・`tt close`・未指定時のユーザー確認（例: `確認`）
    3. 文字列 `tt workspace-close` を含まない（禁則を書くときは完全一致を避ける）
    4. `cp` / コピー実施がスキル手順にあること（取り込みはスキル責務）

#### [NEW] `prompts/manifest/code_content/capabilities/workspace-close.md`
*   **Frontmatter**:
    ```yaml
    ---
    apiVersion: agent.meta/v1
    kind: capability
    id: workspace-close
    uid: 40f9d645-f590-4719-aeb7-4c92baf1878e
    title: Workspace Close
    description: >-
      After PR merge at repo root: confirm merged, pull main, scan local assets,
      apply policy via bin/policy, record audit via bin/audit, restart root apps,
      then tt close.
    body: inline
    tags:
      - baseline
    scripts:
      - scripts/utils/check_pr_merged.sh
      - scripts/utils/scan_local_assets.sh
      - scripts/utils/restart_root_apps.sh
      - bin/policy
      - bin/audit
    ---
    ```
*   **Logic（スキル本文に具体記述。要約禁止）**:

    #### 起動契機
    *   「WS クローズ」「workspace close」等。PR 作成依頼では `pr-prepare` を使う。

    #### Step 1 — 場所と対象（REQ-W1）
    1. **リポジトリ root（main 作業ツリー）** で実行。worktree 内なら root へ移る。
    2. ブランチ未指定なら **ユーザーに確認**（カレント推定禁止）。

    #### Step 2 — マージ確認（REQ-W2）
    1. `./scripts/utils/check_pr_merged.sh <branch>`
    2. 非 0 なら失敗終了。copy / restart / `tt close` しない。

    #### Step 3 — pull（REQ-W3）
    1. `git checkout main`（既に main なら維持）
    2. `git pull`。失敗したら停止。

    #### Step 4 — スキャンと取り込み（REQ-W4）
    1. `./scripts/utils/scan_local_assets.sh --worktree work/<branch>`
    2. 各候補: `./bin/policy lookup --category <cat>`
    3. `found=false` または `action=ask` → ユーザーに:
       - 今回コピーするか
       - 次回 `auto_copy` / `ask` / `skip`
       - 理由 → `./bin/policy upsert --category ... --path-glob ... --action ... --reason ...`
    4. `auto_copy` → 確認スキップして copy
    5. `skip` → copy しない
    6. `workspaces_yaml` は無編集 copy 禁止（skip 徹底）
    7. copy: `cp` で `work/<branch>/<path>` → root `<path>`（親 dir 作成）
    8. 毎回 `./bin/audit append --branch <branch> --path <path> --category <cat> --decision <copy|skip|...> [--copied] [--note ...]`

    #### Step 5 — 再起動（REQ-W7）
    1. `./scripts/utils/restart_root_apps.sh`
    2. 失敗時は **`tt close` せず**報告

    #### Step 6 — 破棄（REQ-W8）
    1. `tt close <branch>`
    2. リモート削除は必須に含めない

    #### 制約
    *   新規 tt サブコマンドを指示しない
    *   フラグ詳細は `bin/policy help` / `bin/audit help` / 各スクリプトへ
    *   正本は manifest。展開は `tt prompt update`

### 4. 展開と README

*   `tt prompt update --target all`
*   #### [MODIFY] `README.md`  
    Push 起動付近に `./scripts/utils/restart_root_apps.sh` への一行参照。

## Step-by-Step Implementation Guide

> 前提: [002-AuditAndPolicyKnowledge](002-AuditAndPolicyKnowledge.md) が実装済み（`bin/policy` / `bin/audit` / `scan_local_assets.sh` 利用可能）。

1. [x] **Red→Green: check_pr_merged**（テスト → スクリプト）
2. [x] **Red→Green: restart_root_apps**（テスト → スクリプト）
3. [x] **Red→Green: skills_workspace_close_test → workspace-close.md**
4. [x] **`tt prompt update --target all`**
5. [x] **README 一行**
6. [x] **Verification Plan** → 総合判定記入

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **Integration Tests**:
   ```bash
   ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "repo" --specify "CheckPRMerged|RestartRootApps|SkillsWorkspaceClose|ScanLocalAssets|SkillsPRPrepare"
   ```
   *   **Log Verification**:
       *   CheckPRMerged: MERGED=0 / OPEN=1 / usage=2
       *   RestartRootApps: dry-run・pid・vapid・失敗伝播
       *   SkillsWorkspaceClose: 必須語句・禁則
       *   ScanLocalAssets / SkillsPRPrepare: 回帰

3. **E2E Tests**:  
   **追加しない。** GUI なし。実 `tt close` は仕様どおり CI 必須外。スキル静的＋スクリプト統合で足りる。

### テスト項目設計（testing-rules §8）

#### ボトムアップ

| Step | 対象 | 試験 |
| :--- | :--- | :--- |
| （002） | policy/audit/scan | 002 の単体・統合 |
| C | check_pr_merged / restart | repo 統合 |
| A | workspace-close スキル | 静的検査 |
| 手動 | 仕様 000 §4.2 | 総合判定の補助 |

#### §8.3

| # | 観点 | 確認 |
|---|------|------|
| 1 | 正常系 | MERGED、dry-run、スキル必須語句 |
| 2 | 異常系 | 未マージ、restart 失敗、usage |
| 3 | 外部連携 | 偽 gh、一時 ROOT、002 CLI 参照 |
| 4 | データ一貫性 | 002 側（本計画は呼び出し） |
| 5 | 状態遷移 | スキル上 ask→upsert→次回 auto（文書） |
| 6 | 設定 | scripts パス、manifest id |
| 7 | 副作用 | restart 失敗で close しない（スキル） |

#### §8.4

1. 網羅性: W1〜W8 / C1/C2 をカバー。W5/W6 は 002。  
2. 証拠: exit・pid・必須文字列。  
3. 迂回排除: 偽 gh、`ROOT` スタブ。  
4. 依存: 002 → 本計画。  

### 総合判定プロセス（testing-rules §9）

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- 全テスト数: build + repo 統合（CheckPRMerged / RestartRootApps / SkillsWorkspaceClose / ScanLocalAssets / SkillsPRPrepare）
- 成功: 全件
- 失敗: 0 件
- 事実上スキップ: 0 件

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | SKIP/TODO なし |
| 2 | 部分的なエラー | ✅ | 異常ログなし |
| 3 | 迂回処理による偽成功 | ✅ | 偽 gh / ROOT スタブで本線検証 |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | GH_BIN / ROOT で注入先を固定 |
| 5 | テスト間の依存・順序問題 | ✅ | specify 単独 PASS |
| 6 | カバレッジの妥当性 | ✅ | W2/W7/C1 静的＋スクリプト統合を新規 |
| 7 | 外部システムの状態 | ✅ | repo のみ（実 gh / 実 close は必須外） |

#### 判定理由
Verification Plan の指定フィルタがすべて PASS。実 `tt close` は仕様どおり CI 必須外。`tt prompt update --target all` 済み。

## Documentation

#### [MODIFY] `README.md`
*   `restart_root_apps.sh` 一行参照。

#### [MODIFY] [001-WorkspaceClose.md](001-WorkspaceClose.md)
*   冒頭に「**置き換え済み → 003-WorkspaceClose**」を明記（既に要改訂注記あり。リンクを 003 に更新）。

## 継続計画について

本パートで仕様 000 の workspace-close 半面と仕様 001 の利用結線（REQ-U1）を閉じる。知識本体は 002。これ以上の Part 分割は不要。
