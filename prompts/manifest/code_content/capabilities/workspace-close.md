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

# Workspace Close

マージ済み PR の feature worktree を閉じる定型手順。候補列挙は `scan_local_assets.sh`、次回ルールは `bin/policy`、実施事実は `bin/audit`、取り込み後は `restart_root_apps.sh`、成功時のみ `tt close` する。

## 起動契機

- ユーザーが「WS クローズ」「workspace close」「ワークスペースを閉じて」等と依頼したときに本スキルを使う。
- PR 作成依頼では本スキルを使わない（`pr-prepare` を使う）。

## Step 1 — 場所と対象

1. **リポジトリ root（main 作業ツリー）** で実行する。いま feature worktree 内にいるなら、root へ移ってから続行する。
2. 対象ブランチが未指定なら、**ユーザーに確認**する（カレントブランチからの推定は禁止）。
3. 以降、対象ブランチを `<branch>`、worktree を `work/<branch>` と書く。

## Step 2 — マージ確認

1. `./scripts/utils/check_pr_merged.sh <branch>` を実行する。
2. 終了コードが非 0、または JSON の `ok` が false なら **失敗終了**する。copy / restart / `tt close` は行わない。
3. 強制 close 用のフラグは設けない・使わない。

## Step 3 — pull

1. `git checkout main`（既に main なら維持）。
2. `git pull`。失敗したら停止する（以降の取り込み・再起動・close はしない）。

## Step 4 — スキャンと取り込み

1. `./scripts/utils/scan_local_assets.sh --worktree work/<branch>` で候補 JSON を得る。
2. 各候補について（候補の `exists` / `path` / `category` を使う）:
   1. `./bin/policy lookup --category <category>` を実行する。
   2. `found=false` または `action=ask` のとき、ユーザーに **確認**する:
      - 今回コピーするか（`exists=false` の候補はコピー不可と説明する）
      - 次回の action（`auto_copy` / `ask` / `skip`）
      - 理由（短文）
      - 決まったら `./bin/policy upsert --category <category> --path-glob <path_glob> --action <action> --reason <reason>`
   3. `action=skip` → copy しない。
   4. `workspaces_yaml` は無編集の raw copy を禁止する（seed も skip。ユーザーが upsert しても raw copy しない）。
   5. **copy 判定の前に存在を確かめる**:
      - 候補 JSON の `exists` が false、または `work/<branch>/<path>` が無い → **copy しない**。`cp` で失敗させない。audit は `decision=skip`（または `missing`）と `--note` に欠落を残す。
      - `exists=true` かつ policy が copy（`auto_copy`、または確認で今回 copy）のときだけ取り込む。
   6. copy する場合:
      - 親ディレクトリを先に作成する。
      - ソースが **ファイル**なら `cp`、**ディレクトリ**なら `cp -a` で `work/<branch>/<path>` → リポジトリ root の `<path>` へ写す（素の `cp` だけでディレクトリを扱わない）。
   7. 毎回 `./bin/audit append --branch <branch> --path <path> --category <category> --decision <copy|skip|missing|...> [--copied] [--note ...]` を実行する。

## Step 5 — 再起動

1. `./scripts/utils/restart_root_apps.sh` を実行する。
2. 失敗したら **`tt close` せず**、ログと pid 状況を報告して停止する。

## Step 6 — 破棄

1. Step 5 が成功したときだけ `tt close <branch>` を実行する。
2. リモートブランチ削除は必須に含めない（ユーザー指示があれば別途）。

## Constraints

- 本スキル用の新規 tt サブコマンドは追加しない・指示しない（展開は既存の `tt prompt update`）。
- フラグ詳細は `bin/policy help` / `bin/audit help` / 各スクリプトの実装と help を正とする。
- 正本は本 manifest。`.cursor/skills/` 等の直編集を正にしない。
