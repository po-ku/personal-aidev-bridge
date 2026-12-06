# 001: 汎用 Audit / Policy 知識

> **関連**: [knowledge-database](../../../../../../prompts/manifest/code_content/capabilities/knowledge-database.md)／ [000-PRPrepareAndWorkspaceClose](000-PRPrepareAndWorkspaceClose.md)（最初の利用例: workspace-close）  
> **仮の決定**: KDB id / CLI 入口名 — `backlog:6456300a-1ba3-407c-bfe5-3a85ba14a5f1`  
> **先送り**: 蒸留・pack・検索 UX の正式化 — `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`

## 1. 背景 (Background)

エージェント運用では、「今回何をしたか」（事実）と「次はどうするか」（ルール）を残したくなる場面が、ワークスペースクローズに限らず繰り返し現れる。

当初は仕様 000 でクローズ専用知識DB `ws-close` に両方が載る想定だったが、次の問題がある。

1. **責務の混同**: クローズ手順（スキル）と、知識の永続化（ゲート CLI）が同じ「ws-close 機能」に見えてしまう。
2. **再利用の欠如**: audit / policy の形はクローズ以外（例: 取り込み判断、運用上の ask/skip）にも使えるのに、ドメイン名に閉じると再発明しやすい。
3. **段階の誤解**: 知識DBの「蓄積」は固有コマンド名ではなく、ドメイン CLI による書き込みである。audit 追記と policy upsert は別入口が自然。蒸留（distill）で audit から policy を畳むのが正式形だが、それは先送り。

本仕様は、**用途を ws-close に限定しない audit / policy 知識**を定義し、クローズはその最初の利用例とする。オーケストレーション（pull / 確認 / cp / restart / `tt close`）は仕様 000 の `workspace-close` スキル側に残す。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

#### 知識の分離

- **REQ-K1: policy と audit を別概念・別コマンド群にする**
  - **policy**: 「次はどうするか」のルール。upsert 可能。
  - **audit**: 「今回何をしたか」の事実。append-only。
  - エージェント向け入口はサブコマンド（または同等の分離された入口）で分ける。1 バイナリに同居してよいが、名前空間は混在させない。

- **REQ-K2: クローズ実行を知識 CLI に含めない**
  - 知識 CLI は永続化と照会のみ。`git pull` / `cp` / 再起動 / `tt close` / ユーザー対話は行わない。
  - それらは利用側スキル（最初は `workspace-close`）の責務。

#### policy

- **REQ-P1: レコード形**
  - 永続レコードは少なくとも次を持つ（UUID 必須・テーブル ID と並列可）:
    - `uuid`（RFC4122、作成時発行）
    - `category`（意味の単位。次回判定の主キー）
    - `path_glob`（具体パスまたは glob。表示・突合用。主キーではない）
    - `action` = `ask` | `auto_copy` | `skip`
    - `reason`
    - `updated_at`（RFC3339 UTC）
  - `action` の意味:
    - `ask` … 次回もユーザー確認
    - `auto_copy` … 次回は確認せず実施（コピー等。実施自体は利用側）
    - `skip` … 次回は実施しない

- **REQ-P2: 操作**
  - `policy-lookup`（category で取得。無ければ not found）
  - `policy-upsert`（同 category は UUID 維持で更新）
  - `policy-list`

#### audit

- **REQ-A1: レコード形**
  - 永続レコードは少なくとも次を持つ:
    - `uuid`
    - `at`（RFC3339 UTC）
    - `branch`（または同等の作業文脈 ID）
    - `path`（実パス。表示・追跡用）
    - `category`
    - `decision`（例: `copy` | `skip` | `ask_declined`）
    - `copied`（bool。実施有無）
    - `note`

- **REQ-A2: 操作**
  - `audit-append`（追記のみ。更新・削除 API は本仕様の Must 外）
  - `audit-list`（任意で branch 等フィルタ）

#### 置き場とゲート

- **REQ-S1: 知識DBとして置く**
  - `{kdb-root}/<kdb-id>/`（既定 kdb-root は `shared/kdb`）に corpus（Git 正本候補）と data（gitignore）を持つ。
  - エージェントはファイル／DB を直接いじらず、目的別 CLI 経由とする（knowledge-database 契約）。
  - **仮**: 単一 KDB に policy と audit の両レコードを載せる。KDB id / バイナリ名は仮 — `backlog:6456300a-1ba3-407c-bfe5-3a85ba14a5f1`（例示 id: `agent-decision`）。

- **REQ-S2: 成功契約**
  - 操作成功は stdout の JSON 一つ。
  - `help` は英語・固定見出し・ストア空でも読める。
  - 終了コードは 0 success / 1 business / 2 usage を基本とする。

- **REQ-S3: `tt` 新サブコマンドは範囲外**
  - `tt policy` / `tt audit` のような tt 本体追加はしない。
  - registry の pipeline（`status|distill|dump|merge|pack`）は薄い入口でよい。ドメイン操作は独立 CLI。

#### 最初の利用例（仕様 000 との接続）

- **REQ-U1: workspace-close が最初の利用側**
  - 仕様 000 の取り込み判定は、本知識の policy-lookup / upsert と audit-append を呼ぶ。
  - 初回候補カテゴリ例（利用側の分類。知識本体はカテゴリ文字列を制約しすぎない）:
    - `vapid_env` / `tmp/vapid.env`
    - `push_subscriptions` / `settings/push_subscriptions.yaml`
    - `workspaces_yaml` / `settings/workspaces.yaml`（無編集コピー禁止 → 通常 `skip`）
    - `backlog_data` / `shared/kdb/backlog/data/**`
    - その他 → 適切な category、無ければ ask
  - シードポリシー（既知 category の初期 `action`）は本仕様の任意要件。

### 2.2 任意要件 (Nice to Have)

- **REQ-O1: 初回シード**
  - push 関連等の既知 category を corpus にシードしてよい（例: vapid/push=`ask`、workspaces/backlog_data=`skip`）。
- **REQ-O2: 候補スキャンヘルパ**
  - worktree 上の候補パス列挙は利用側にあっても、知識 CLI の読み取り専用ヘルパとして置いてもよい。ただし **コピーはしない**。

### 2.3 制約・対象外

- 蒸留（distill）で audit から policy を自動生成する本実装は対象外 — `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`
- corpus への audit pack・保持期間・検索 UX の厚い実装は対象外（同上）
- workspace-close の手順本体（マージ確認・pull・restart・`tt close`）は仕様 000 の範囲（本仕様は知識側のみ）
- pr-prepare は本仕様の対象外（仕様 000 / 計画 000 で扱い済み）

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart LR
  subgraph skill [利用側スキル例: workspace-close]
    S1[候補発見] --> S2[policy-lookup]
    S2 --> S3{ask?}
    S3 -->|yes| S4[ユーザ確認と policy-upsert]
    S3 -->|auto/skip| S5[実施 or スキップ]
    S4 --> S5
    S5 --> S6[audit-append]
  end

  subgraph kdb [汎用 policy/audit 知識]
    P[policy store]
    A[audit store]
  end

  S2 --> P
  S4 --> P
  S6 --> A
```

### 3.1 コンポーネント

| 要素 | 役割 |
| --- | --- |
| 知識ストア | policy / audit レコードの永続化（data + corpus） |
| 目的別 CLI | `policy-*` / `audit-*`（+ 任意の薄い pipeline） |
| タイミングスキル | いつ呼ぶか。最初は仕様 000 の `workspace-close`。必要なら本知識専用の短い capability を足してもよい |
| 利用側オーケストレーション | 仕様 000 のスキル・スクリプト |

### 3.2 蓄積と蒸留の関係

| 段階 | 本仕様での扱い |
| --- | --- |
| 蓄積 | `audit-append` / `policy-upsert`（固有コマンド名「accumulate」は無い） |
| 蒸留 | Must 外。将来 audit 履歴から policy を整理する想定 |
| 退避・再構築 | pipeline は薄いスタブ可。正式化は先送り backlog |

### 3.3 設計上の決定（本仕様で確定）

1. policy と audit は別概念・別コマンド群。
2. 知識 CLI はクローズ実行を含まない。
3. 判定主キーは policy の `category`。パスは表示・突合用。
4. 最初の利用例は workspace-close（仕様 000）。知識自体はクローズ専用にしない。
5. 正式 distill / pack / 検索は先送り — `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`。
6. KDB id / bin 名は仮 — `backlog:6456300a-1ba3-407c-bfe5-3a85ba14a5f1`。

### 3.4 旧計画との関係

- [plans/001-WorkspaceClose.md](../plans/001-WorkspaceClose.md) は、クローズ専用 `ws-close` 前提のため **本仕様承認後に改訂または置き換え**する（未実装のまま本 idea を正とする）。

---

## 4. 検証シナリオ (Verification Scenarios)

### 4.1 policy / audit CLI（知識単体）

1. 空ストアで `policy-lookup --category vapid_env` → not found（成功 JSON、`found=false`）。
2. `policy-upsert` で `action=ask` を登録 → 同 category で lookup 成功。UUID が付く。
3. 同 category を `action=auto_copy` で upsert → UUID 維持、action 更新。
4. `audit-append` で copy イベントを 1 件追記 → `audit-list` で見える。
5. 不正 `action` → 非 0（usage または business）と `ok:false`。
6. 知識 CLI を呼んでも worktree ファイルがコピーされない（副作用なし）。

### 4.2 利用例: workspace-close（仕様 000 との結合イメージ）

1. クローズ手順中、候補 category を policy-lookup。`ask` または未登録ならユーザー確認のうえ upsert。
2. 実施有無を audit-append。
3. 次回同じ category が `auto_copy` なら確認を飛ばし、audit だけ残る。
4. `workspaces_yaml` は通常 skip（無編集コピーしない）。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
| --- | --- |
| REQ-K1 / P2 / A2 | CLI 単体（または feature 単体）で policy-* / audit-* の JSON・終了コード |
| REQ-K2 | テストで CLI 実行後に一時 worktree ファイルが増減しないこと。スキル静的検査で「CLI が cp/tt close しない」旨 |
| REQ-P1 / A1 | ラウンドトリップ（upsert→lookup、append→list）でフィールド一致 |
| REQ-S1 / S2 | `--root` 一時ディレクトリ、help が空ストアで読めること |
| REQ-U1 | 仕様 000 側スキルが本 CLI を呼ぶ静的検査（実装計画で具体化）。結合の破壊的 close は CI 必須にしない |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. 知識 CLI / スクリプト系（実装配置に合わせる）:
   `scripts/process/integration_test.sh --categories "repo" --specify "Policy|Audit|AgentDecision|WorkspaceClose"`

3. agentd / web 本体を変更しない場合、それらのカテゴリ追加実行は必須としない。

---

## 6. 決定事項（決着）

| 項目 | 決定 |
| --- | --- |
| 範囲 | 汎用 policy / audit 知識。クローズ専用にしない |
| 分離 | policy と audit は別コマンド群 |
| 実行 | 知識 CLI に pull/cp/restart/tt close を含めない |
| policy 主キー | category（path_glob は付随） |
| 利用例 | workspace-close（仕様 000）が最初 |
| distill / 正式 pack | 先送り `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931` |
| KDB id / bin 名 | 仮 `backlog:6456300a-1ba3-407c-bfe5-3a85ba14a5f1` |
