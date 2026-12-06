# 000-PRPrepare

> **Source Specification**: [000-PRPrepareAndWorkspaceClose.md](../ideas/000-PRPrepareAndWorkspaceClose.md)  
> **本計画の範囲**: **`pr-prepare` のみ**。`workspace-close` / `ws-close` 知識DB / 再起動スクリプト / `tt close` 連携は **本計画では実装しない**（後続計画へ先送り）。

## Goal Description

PR 作成依頼時の定型手順をエージェント向けスキル `pr-prepare` として固定する。対象 WS を決め、Bugbot サブエージェントで差分レビューし、high 以上を改修（または明示許可）したうえで、既存 `create-pull-request` まで一連で完了させる。正本は manifest capability。`tt` 新サブコマンドは追加しない。

## User Review Required

None.（`workspace-close` 側の CLI 名・audit・シード方針は本計画の対象外のため、後続計画で再度確認する。）

## Requirement Traceability

> **Traceability Check**: 仕様のうち本計画で実装するものと、先送りするものを明示する。

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-C1: 別スキルとして提供（本計画は `pr-prepare` のみ追加） | Proposed Changes > `pr-prepare.md`。`workspace-close` は後続計画 |
| REQ-C2: `tt` 新サブコマンドなし。Cursor 以外でも同じ手順 | スキルは manifest + `tt prompt update`。CLI 追加なし |
| REQ-P1: 対象はブランチ/`work/<branch>`、省略時 current | `pr-prepare.md` Logic |
| REQ-P2: Bugbot サブエージェント実起動 | `pr-prepare.md`（起動プロンプト形状をスキルに記述） |
| REQ-P3: high 改修 / medium·low 記録 / 未改修 high は許可時のみ PR 可 | `pr-prepare.md` Logic |
| REQ-P4: 既存 create-pull-request を含む | `pr-prepare.md` で `{{procedure:create-pull-request}}` |
| REQ-O1: create-pull-request を薄い参照で呼ぶ | 同上（本計画で実装） |
| REQ-W1〜W8 / REQ-O2 | **本計画では実装しない**（後続の workspace-close 計画へ先送り） |
| 制約: 実 Bugbot クラウド課金の E2E 自動化は必須としない | Verification Plan（静的検査 + 手順レビュー） |
| 検証シナリオ 4.1 | Verification Plan + 静的検査。4.2 は対象外 |

## Proposed Changes

依存関係順・テスト先行（TDD）。Go バイナリや KDB は本計画に含めない。

### 1. 静的検査（repo 統合テスト）

#### [NEW] `tests/integration/repo/skills_pr_prepare_test.go`
*   **Description**: `pr-prepare` 正本が必須手順を欠かさないことを失敗ファーストで固定する。実 Bugbot 起動や実 `gh pr create` は行わない。
*   **ケース（テーブル駆動）**:
    1. `prompts/manifest/code_content/capabilities/pr-prepare.md` が存在する。
    2. frontmatter に `kind: capability` と `id: pr-prepare` がある。
    3. 本文に次をすべて含む（大文字小文字は正規化して比較してよい）:
       - 対象省略時が current である旨（例: `current` / `カレント` / `省略` のいずれかと対象決定の文脈）
       - `bugbot`（サブエージェント種別）
       - `Full Repository Path:`
       - `Diff: branch changes`
       - `high`（改修方針）
       - 未改修 high 時のユーザー許可（例: `許可` または `waiver` / `explicit`）
       - `{{procedure:create-pull-request}}`（薄い参照。手順全文の複製ではないこと）
    4. 本文に `tt pr-prepare` のような **新規 tt サブコマンド指示が無い**こと（REQ-C2）。
*   **Logic**:
    ```go
    func TestSkillsPRPrepareManifest(t *testing.T) {
        root := repoRoot(t) // 既存 module_layout_test.go と同型の ../../..
        path := filepath.Join(root, "prompts/manifest/code_content/capabilities/pr-prepare.md")
        raw, err := os.ReadFile(path)
        if err != nil {
            t.Fatalf("read pr-prepare.md: %v", err)
        }
        text := string(raw)
        // split frontmatter --- ... ---
        // assert kind/id
        // assert required substrings
        // assert !strings.Contains(text, "tt pr-prepare")
    }
    ```

### 2. pr-prepare スキル（manifest 正本）

#### [NEW] `prompts/manifest/code_content/capabilities/pr-prepare.md`
*   **Description**: PR 作成依頼時の一連手順（対象決定 → Bugbot → 指摘対応 → create-pull-request）。
*   **Technical Design（frontmatter）**:
    ```yaml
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
    ```
*   **Logic（スキル本文に書く手順。要約禁止・具体手順を再記述）**:

    #### 起動契機
    *   ユーザーが「PR を作って」「pr prepare」「create PR」等、PR 作成を依頼したときに本スキルを使う。
    *   WS クローズ依頼では本スキルを使わない（`workspace-close` は別計画）。

    #### Step A — 対象ワークスペース決定（REQ-P1）
    1. ユーザーが **ブランチ名** を指定した場合: 対象は `work/<branch>/`（絶対パスに解決）。リポジトリ root からの相対でも、すでに絶対でもよい。
    2. ユーザーが **`work/<branch>` パス** を指定した場合: それを対象 WS とする。
    3. **省略時**: **カレント（current）ワークスペース**を対象とする。  
       - カレントの絶対パスは `git rev-parse --show-toplevel` で得る。  
       - ブランチ名は `git rev-parse --abbrev-ref HEAD` で得る（記録・報告用）。
    4. 以降の Bugbot 起動では、この対象の **絶対パス** を `Full Repository Path` に使う。

    #### Step B — Bugbot サブエージェント実起動（REQ-P2）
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

    #### Step C — 指摘の扱い（REQ-P3）
    1. **high 以上**: 基本的に改修する。
    2. **medium / low**: 記録のみでよい（必須改修としない）。ユーザーへの報告には残す。
    3. 改修が大きすぎる・スコープ外と判断したら、改修前にユーザー確認する。
    4. **未改修の high が残っている状態**:
       - ユーザーの **明示許可**が無ければ、Step D（PR 作成）に進まない。
       - 明示許可があれば、未改修 high を報告したうえで Step D に進んでよい。
    5. Bugbot が見つけた指摘を、ユーザーが改修を依頼する前に勝手に「レビューだけ」で終わらせて PR しないこと。本スキルの既定ゴールは PR 作成まで（許可・失敗で止まった場合を除く）。

    #### Step D — create-pull-request（REQ-P4 / REQ-O1）
    1. Step C 完了（または未改修 high の明示許可）の後、既存手順 `{{procedure:create-pull-request}}` を実行する。
    2. コミット漏れ確認・小口 commit・`git push`・`GITHUB_TOKEN=` 付き `gh pr create` の詳細は **本スキルに複製しない**。procedure 側を正とする。
    3. 運用者から見て「PR 作成依頼 → レビュー改修 → PR 作成」が一連で完了すること。

### 3. 展開（生成物。正本ではない）

*   スキル追加後に `tt prompt update --target cursor`（共有時は `all`）を実行し、`.cursor/skills/pr-prepare/SKILL.md` 等へ展開する。
*   `.cursor/skills/` を手編集して正本にしない（`prompt-manifest-update` 契約）。

## Step-by-Step Implementation Guide

1. [x] **Red: 静的検査テスト**  
   - `tests/integration/repo/skills_pr_prepare_test.go` を追加する。  
   - `./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "repo" --specify "SkillsPRPrepare"` で、ファイル未存在により失敗することを確認する。
2. [x] **Green: manifest に `pr-prepare.md` を追加**  
   - Proposed Changes の frontmatter と Step A〜D を欠けなく書く。  
   - 同じ統合テストが通ることを確認する。
3. [x] **展開**  
   - `tt prompt update --target cursor`（必要なら `all`）。  
   - 生成された `SKILL.md` に Bugbot 起動形と `create-pull-request` 参照が残っていることを目視確認する（展開の機械検証は任意。必須証拠は manifest 静的検査）。
4. [x] **Verification Plan を実行**し、**総合判定（testing-rules §9）** を計画書末尾に記録する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   本計画は Go 製品コードを変更しない。既存ユニットの回帰確認として実行する。

2. **Integration Tests（repo・選択実行）**:
   ```bash
   ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "repo" --specify "SkillsPRPrepare"
   ```
   *   **Log Verification**: `TestSkillsPRPrepareManifest` が PASS。必須語句・`{{procedure:create-pull-request}}`・`tt pr-prepare` 禁止が満たされていること。

3. **E2E Tests**:  
   **本計画では新規 E2E テストコードは追加しない。**  
   理由: GUI 変更なし。実 Bugbot クラウド課金の自動化は仕様 §2.3 で必須外。検証は manifest 静的検査で足りる（仕様 §5 の REQ-P1〜P4 行と同旨）。

4. **agentd / web カテゴリ**: 本計画で本体を変更しないため追加実行は不要。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序

| Step | 対象 | 試験 |
| :--- | :--- | :--- |
| C（末端） | manifest 正本の必須内容 | `TestSkillsPRPrepareManifest` |
| A（手順） | エージェントがスキルに従う一連 | 仕様 4.1 の手動シナリオ（CI 必須外） |

本計画に中間レイヤ（CLI/ストア）は無い。

#### 観点チェックリスト（§8.3）

| # | 観点 | 本計画での確認 |
|---|------|----------------|
| 1 | 正常系 | 必須語句・procedure 参照・capability frontmatter |
| 2 | 異常系・境界 | `tt pr-prepare` 禁止。ファイル欠落でテスト失敗 |
| 3 | 外部連携 | 対象外（実 Bugbot / gh は CI 外） |
| 4 | データ一貫性 | 対象外（永続ストアなし） |
| 5 | 状態遷移 | スキル手順上の high 許可ゲートを文書で固定（静的に「許可」言及） |
| 6 | 設定・構成 | `kind`/`id`/`tags: baseline` |
| 7 | 副作用 | `.cursor/skills` 直編集を手順に含めない |

#### セルフレビュー結果（§8.4）

1. **網羅性**: REQ-P1〜P4 / C1（pr-prepare 分）/ C2 / O1 の自動可能範囲を静的検査でカバー。実起動と改修判断はスキル手順＋手動 4.1。  
2. **証拠の十分性**: 「ファイルがある」だけでなく必須手順文字列と薄い参照・禁則を確認する。  
3. **迂回排除**: 展開先ではなく **manifest 正本**を読む。  
4. **依存関係**: 単一レイヤのため破綻なし。  

**判定**: 上記グリーンなら本計画スコープの自動証拠として十分。

### 総合判定プロセス（testing-rules §9）

全自動テスト成功後、実装者は §9.2 のチェックを行い、計画書末尾（または walkthrough）に §9.3 フォーマットで記録する。

### 総合判定結果

**判定**: ✅ 動作確認完了（条件付き: 実 Bugbot 起動・実 PR 作成の一連は仕様どおり手動シナリオ 4.1）

#### テスト結果サマリ
- 全テスト数: build パイプライン（frontend 65 + Go root/features）+ 統合 `TestSkillsPRPrepareManifest` 1
- 成功: 上記すべて PASS
- 失敗: 0
- 事実上スキップ: 0（`t.Skip` なし）

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | Skip マーカーなし |
| 2 | 部分的なエラー | ✅ | 統合ログは PASS のみ。frontend の act(...) stderr / 意図的な reconnect stdout は既存試験の既知ノイズ |
| 3 | 迂回処理による偽成功 | ✅ | 正本 `prompts/manifest/.../pr-prepare.md` を直接読取。展開先だけ見ていない |
| 4 | アダプタ・コンフィグ | ✅ | capability frontmatter `kind`/`id` と必須語句を固定 |
| 5 | テスト間依存 | ✅ | 単独 `--specify SkillsPRPrepare` で同結果 |
| 6 | カバレッジ妥当性 | ✅ | REQ-P1〜P4/C2/O1 の静的証拠あり。実 Bugbot/gh は仕様対象外 |
| 7 | 外部システム状態 | ✅ | ファイル読取のみ。外部サービス非依存 |

#### 判定理由
自動検証は計画どおりグリーン。展開後の `.cursor/skills/pr-prepare/SKILL.md` に Bugbot 固定形と create-pull-request 参照（展開済みパス）を目視確認済み。実エージェント一連（4.1）は CI 外のため条件付きだが、本計画スコープの完了条件は満たす。

## Documentation

#### [MODIFY] なし（必須）
*   `prompts/specifications` 配下に更新対象なし。  
*   README の再起動手順など workspace-close 関連は本計画で触らない。

#### 展開メモ
*   `tt prompt update --target cursor`（または `all`）。正本は常に `prompts/manifest/code_content/capabilities/pr-prepare.md`。

## 継続計画について

本仕様の残り（`workspace-close`、`ws-close` 知識DB、`check_pr_merged.sh`、`restart_root_apps.sh`、`tt close` 連携、REQ-O2 シード）は **後続の実装計画**で扱う。本計画の完了条件に含めない。
