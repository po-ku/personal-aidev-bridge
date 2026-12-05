---
apiVersion: agent.meta/v1
kind: capability
id: pr-prepare
uid: 3f8eacd4-4d25-4f5e-b69f-a740147b9b10
title: PR Prepare
description: >-
  Before creating a PR: resolve target workspace, run Bugbot subagent review,
  fix high findings (or get explicit user waiver), then run create-pull-request.
body: inline
tags:
  - baseline
---

# PR Prepare

PR 作成依頼時の定型手順。対象ワークスペースを決め、Bugbot サブエージェントで差分レビューし、high 以上を改修（または明示許可）したうえで、既存の create-pull-request まで一連で完了させる。

## 起動契機

- ユーザーが「PR を作って」「pr prepare」「create PR」等、PR 作成を依頼したときに本スキルを使う。
- WS クローズ依頼では本スキルを使わない（`workspace-close` は別スキル／別計画）。

## Step A — 対象ワークスペース決定

1. ユーザーが **ブランチ名** を指定した場合: 対象は `work/<branch>/`（絶対パスに解決）。リポジトリ root からの相対でも、すでに絶対でもよい。
2. ユーザーが **`work/<branch>` パス** を指定した場合: それを対象 WS とする。
3. **省略時**: **カレント（current）ワークスペース**を対象とする。
   - カレントの絶対パスは `git rev-parse --show-toplevel` で得る。
   - ブランチ名は `git rev-parse --abbrev-ref HEAD` で得る（記録・報告用）。
4. 以降の Bugbot 起動では、この対象の **絶対パス** を `Full Repository Path` に使う。

## Step B — Bugbot サブエージェント実起動

1. 「同水準の自己レビュー」だけで代替してはならない。
2. `bugbot` が利用可能なサブエージェント種別として提供されている場合、**ちょうど 1 つ**起動する:
   - `subagent_type: "bugbot"`
   - `description: "Bugbot"`
   - `run_in_background: false`（ユーザーが背景実行を明示した場合のみ true）
   - プロンプトは次の固定形のみ（余分な前置きを付けない）:

     ```text
     Full Repository Path: <target workspace absolute path>
     Diff: branch changes
     ```

   - 既定の Diff は `branch changes`。ユーザーが未コミット差分のみを指示したときだけ `uncommitted changes` に変える。
   - `Base Branch` / `Custom Instructions` 行は、ユーザーが明示したときだけ追加する。
3. 起動前に自分で diff を計算しない（Bugbot 側が計算する）。
4. 呼び出し形状誤り（Path 欠落・Diff 欠落・型違い）で失敗したら、形を直して **1 回だけ**即リトライ。それ以外の失敗も 1 回まで再試行し、なお失敗ならユーザーに短く報告して停止する。
5. `bugbot` が利用できない場合: 黙って自己レビューへ落とさない。ユーザーに「Bugbot サブエージェントが使えない」と伝え、停止するか明示許可を求める。
6. 結果の要約:
   - 差分なし → その旨を一文で報告
   - 指摘なし → `Bugbot found no bugs` 相当を報告
   - 指摘あり → Severity 降順の表（列: Severity, Location (`file:line`), Finding）

## Step C — 指摘の扱い

1. **high 以上**: 基本的に改修する。
2. **medium / low**: 記録のみでよい（必須改修としない）。ユーザーへの報告には残す。
3. 改修が大きすぎる・スコープ外と判断したら、改修前にユーザー確認する。
4. **未改修の high が残っている状態**:
   - ユーザーの **明示許可**が無ければ、Step D（PR 作成）に進まない。
   - 明示許可があれば、未改修 high を報告したうえで Step D に進んでよい。
5. Bugbot が見つけた指摘を、ユーザーが改修を依頼する前に勝手に「レビューだけ」で終わらせて PR しないこと。本スキルの既定ゴールは PR 作成まで（許可・失敗で止まった場合を除く）。

## Step D — create-pull-request

1. Step C 完了（または未改修 high の明示許可）の後、既存手順 `{{procedure:create-pull-request}}` を実行する。
2. コミット漏れ確認・小口 commit・`git push`・`GITHUB_TOKEN=` 付き `gh pr create` の詳細は **本スキルに複製しない**。procedure 側を正とする。
3. 運用者から見て「PR 作成依頼 → レビュー改修 → PR 作成」が一連で完了すること。

## Constraints

- 本スキル用の新規 tt サブコマンドは追加しない・指示しない（既存の `tt prompt update` による展開のみ）。
- 正本は本 manifest。`.cursor/skills/` 等の直編集を正にしない。展開は `tt prompt update`。
