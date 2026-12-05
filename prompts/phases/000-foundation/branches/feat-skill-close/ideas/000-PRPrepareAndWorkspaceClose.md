# 000: PR Prepare と Workspace Close スキル

> **関連**: [create-pull-request](../../../../../../prompts/manifest/code_content/procedures/create-pull-request.md)／ [knowledge-database](../../../../../../prompts/manifest/code_content/capabilities/knowledge-database.md)／ `tt open` / `tt close`  
> **検討メモ**: [feat-skill-close-spec-notes.md](../../../../../../tmp/feat-skill-close-spec-notes.md)（作業中退避）  
> **先送り**: ws-close audit / KDB 正式化 — `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`

## 1. 背景 (Background)

ブランチ作業の終盤は毎回似た手順になるが、現状はエージェントと運用者の場当たり的な手順に依存している。

1. **PR 前**: 差分の品質確認（Bugbot 級）と high 以上の改修、その後の push / PR 作成が分かれており、依頼のたびに手順が揺れる。
2. **マージ後の WS クローズ**: `origin/main` への pull、gitignore 資産（例: `tmp/vapid.env`、`settings/push_subscriptions.yaml`）の本体取り込み、アプリ再起動、`tt close` による破棄、が手作業。取り込む／取り込まない判断がスキルに焼き付くと、ケースが増えるたびにスキル更新が必要になる。
3. **実例**: `feat-push-notification` クローズ時、コミット済み差分は本体コピー不要だった一方、VAPID 鍵と購読 YAML はコピー推奨、`settings/workspaces.yaml` はそのままコピー不可、といったパス固有の判断が発生した。

本仕様は、上記を **エージェント向けスキル 2 本**として固定し、判断の再利用は **スキル本文ではなく知識DB（ws-close）** に蓄える。スキルは Cursor 以外のエージェントにも `tt prompt update` で展開できる形（manifest 正本）とする。`tt` への新サブコマンド追加自体は範囲外とする。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

#### 共通

- **REQ-C1: 別スキルとして提供する**
  - `pr-prepare`（仮称）と `workspace-close`（仮称）は **別スキル**とする。
  - 起動契機: PR 作成の依頼があったとき → `pr-prepare`。WS クローズの依頼があったとき → `workspace-close`。
  - 正本は `prompts/manifest/code_content/capabilities/` に置き、各エージェントへは既存どおり `tt prompt update --target <name>` で展開する（`.cursor/skills/` 等の直編集を正にしない）。

- **REQ-C2: `tt` 新サブコマンドは範囲外**
  - 本仕様で `tt pr-prepare` / `tt workspace-close` のような CLI エントリを追加しない。
  - ただし成果物（スキル・再起動スクリプト・ws-close 知識の入口）は、Cursor 以外のエージェントでも同じ手順を辿れること。

#### pr-prepare

- **REQ-P1: 対象ワークスペース**
  - ブランチ名または `work/<branch>` を指定できること。
  - **省略時はカレント（current）ワークスペース**を対象とする。

- **REQ-P2: Bugbot 級レビューはサブエージェント起動**
  - 「bugbot と同程度」は **Bugbot サブエージェントを実際に起動**して差分レビューすること（同水準の自己レビューのみでは不足）。

- **REQ-P3: 指摘の扱い**
  - **high 以上**は基本的に改修する。
  - **medium / low** は記録のみでよい（必須改修としない）。
  - 改修が大きくスコープ外のときはユーザー確認する。
  - **未改修の high が残っていても、ユーザーの明示許可があれば** 後続の PR 作成に進んでよい。許可が無ければ PR 作成に進まない。

- **REQ-P4: 既存 create-pull-request を含む**
  - 差分確認・改修の後、既存の `create-pull-request` 手順（コミット漏れ確認・push・`gh pr create`）までを本スキルの範囲に含める。
  - 既存スキルを呼び出す／手順を統合する形のいずれでもよいが、運用者から見て「PR 作成依頼 → レビュー改修 → PR 作成」が一連で完了すること。

#### workspace-close

- **REQ-W1: 実行場所と対象**
  - **リポジトリ root（main 作業ツリー）で実行**する前提とする。
  - 対象ブランチ未指定のときは **ユーザーに確認**してから進む（暗黙のカレント推定をしない）。

- **REQ-W2: マージ確認**
  - 対象ブランチの PR が **マージ済み**であることを確認する。未マージなら **失敗終了**する（強制 close オプションは設けない）。

- **REQ-W3: root で pull**
  - root の `main` で `git pull`（または同等の fast-forward 取り込み）を行う。

- **REQ-W4: 本体への取り込み判定**
  - WS（`work/<branch>/`）に、本体へ取り込むべきローカル資産が無いか確認する。
  - 初回候補の例（スキルにハードコードしすぎず、発見＋知識DB 参照で扱う）:
    - `tmp/vapid.env`
    - `settings/push_subscriptions.yaml`
    - `settings/workspaces.yaml`（パス書き換えが必要。無編集コピー禁止）
    - backlog / kdb の `data/` など gitignore 作業データ
    - その他の未追跡・ローカル限定ファイル
  - 判断は **過去の ws-close 知識を参照**する。
  - **初めて**、または記録が「次回も確認する（ask）」なら **ユーザー確認**する。確認では少なくとも次を取る:
    - 実施可否
    - 次回自動実施可否（`auto_copy` / `ask` / `skip`）
    - 判断内容の記録
  - コピーした／しなかったファイルは **audit として記録**する。

- **REQ-W5: 判断キーはカテゴリ＋パス**
  - 知識のキーは **カテゴリ（意味）と具体パス（または path glob）の両方**を持つ。
  - 次回判定の主キーはカテゴリ。audit とユーザー向け表示には実パスを残す。

- **REQ-W6: 判断・audit の置き場（本仕様の MVP）**
  - 新規知識DB **`ws-close`** を `shared/kdb/ws-close/` に置く（corpus は Git 正本候補、data は gitignore）。
  - エージェントは DB/ファイルを直接いじらず、目的別 CLI（`tt kdb ws-close …` または同等の薄い入口）経由とする。
  - 本仕様の範囲:
    - 判断ポリシーの lookup / upsert
    - append-only の audit 最小（イベント追記と一覧）
  - 蒸留・pack・保持期間・検索 UX など知識DB 正式化は本仕様の Must 外（先送り） — `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`

- **REQ-W7: 取り込み後の再起動**
  - 取り込み完了後、root の **agentd / web を再起動**する。
  - 再起動手順は **専用スクリプト**（例: `scripts/utils/restart_root_apps.sh` 仮称）に切り出し、スキルからはそのスクリプトを呼ぶ。
  - スクリプトは pid / 設定パス / VAPID env の有無など、現行 README 運用と矛盾しないこと。

- **REQ-W8: 破棄は `tt close`**
  - 取り込み・再起動の後、対象ブランチに対して **`tt close <feature>` を実行**して WS を破棄する。
  - リモートブランチ削除は本スキルの必須に含めない（`tt close` の既存挙動に従う）。

### 2.2 任意要件 (Nice to Have)

- **REQ-O1: pr-prepare から create-pull-request を capability 参照で薄く呼ぶ**
  - 手順全文の複製を避け、manifest の参照で既存 PR 作成手順に寄せる。
- **REQ-O2: ws-close 初回シード**
  - push 関連（`vapid.env` / `push_subscriptions.yaml`）など既知カテゴリの初期ポリシーを corpus にシードしてよい。

### 2.3 制約・対象外

- `tt` への新サブコマンド追加（close / prepare の CLI 化）は対象外。
- 強制 close（未マージ PR の破棄）は対象外。
- ws-close 知識DB の正式四段階（蒸留・退避・再構築の厚い実装）は対象外（先送り backlog）。
- 実 Browser / 実 Bugbot クラウド課金の E2E 自動化は必須としない（サブエージェント起動手順の文書化と、可能な範囲の結合テストで足りる）。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart TB
  subgraph prep [pr-prepare]
    P1[対象 WS 決定] --> P2[Bugbot サブエージェント]
    P2 --> P3[high 改修 / 記録]
    P3 --> P4[create-pull-request]
  end

  subgraph close [workspace-close]
    C1[root で実行 / ブランチ確認] --> C2[PR マージ確認]
    C2 --> C3[main pull]
    C3 --> C4[資産スキャン]
    C4 --> C5[ws-close lookup]
    C5 --> C6{ask?}
    C6 -->|yes| C7[ユーザ確認と upsert]
    C6 -->|auto/skip| C8[コピー or スキップ]
    C7 --> C8
    C8 --> C9[audit append]
    C9 --> C10[restart_root_apps.sh]
    C10 --> C11["tt close feature"]
  end
```

### 3.1 スキル配置

| スキル（仮称） | 正本 | 展開 |
| --- | --- | --- |
| `pr-prepare` | `prompts/manifest/code_content/capabilities/pr-prepare.md` | `tt prompt update` |
| `workspace-close` | `prompts/manifest/code_content/capabilities/workspace-close.md` | 同上 |

スキル本文には「いつ・何を呼ぶか」を書き、操作詳細は CLI `help` と既存スキル参照に寄せる（knowledge-database 契約に整合）。

### 3.2 ws-close 知識（MVP）

| 種別 | 内容例 |
| --- | --- |
| 判断レコード | `uuid`, `category`, `path_glob`, `action`=`ask`\|`auto_copy`\|`skip`, `reason`, `updated_at` |
| audit イベント | `uuid`, `at`, `branch`, `path`, `category`, `decision`, `copied` bool, `note` |

判断の突き合わせ: スキャンしたパスをカテゴリへ分類 → カテゴリ（および path_glob）で lookup → 無ければ ask。

### 3.3 再起動スクリプト

- root 向けに agentd / web を止めて起動し直す。
- web は `tmp/vapid.env` が有れば README 同様に source してから起動する。
- スキルはスクリプト成功を前提に `tt close` へ進む（失敗時は close せず報告）。

### 3.4 設計上の決定（本仕様で確定）

1. スキルは 2 本。契機は「PR 作成依頼」「WS クローズ依頼」。
2. 判断はスキル更新ではなく `ws-close` 知識へ。
3. 判断キーはカテゴリ＋パス。
4. audit は本仕様で最小 append。正式 KDB 化は別 — `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931`。
5. 破棄は `tt close`。未マージは失敗終了。

---

## 4. 検証シナリオ (Verification Scenarios)

### 4.1 pr-prepare

1. カレント WS で「PR を作って」と依頼する（対象省略）→ カレントが対象になり、Bugbot サブエージェントが起動する。
2. high 指摘を改修したうえで、既存手順どおり push と `gh pr create` まで進む。
3. high を意図的に残し、ユーザーが「このまま PR してよい」と許可 → PR 作成まで進む。許可しない → PR 作成しない。
4. medium / low のみの指摘 → 必須改修せず記録し、PR 作成に進める。

### 4.2 workspace-close（feat-push-notification 相当の再現イメージ）

1. root で「WS クローズ」と依頼しブランチ未指定 → ユーザー確認を求める。
2. 対象 PR が未マージ → 失敗終了し、`tt close` しない。
3. マージ済みブランチを指定 → root で pull → WS をスキャン。
4. 初回の `tmp/vapid.env` / `settings/push_subscriptions.yaml` → ユーザー確認。コピー可否と「次回自動可否」を聞き、判断を ws-close に記録。コピー有無を audit に残す。
5. `settings/workspaces.yaml` は無編集コピーしない（確認または skip）。
6. 取り込み後、再起動スクリプトで root の agentd / web が立ち上がる。
7. `tt close <branch>` で worktree が消える。
8. 同じカテゴリを次回クローズで扱うとき、`auto_copy` なら確認を飛ばしてコピーし、audit だけ残る。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
| --- | --- |
| REQ-C1 / スキル正本 | manifest に capability が存在し、`tt prompt update --target cursor`（および他 1 ターゲット）で skills に展開されること |
| REQ-P1〜P4 | スキル手順のレビュー＋（可能なら）サブエージェント起動を要する手動シナリオ 4.1。自動では「スキルが Bugbot 起動と create-pull-request 参照を含む」静的検査 |
| REQ-W2 | 未マージ時に非 0 終了するガードを、スクリプトまたは CLI テストで固定（モック / 偽 gh 結果でも可） |
| REQ-W5 / W6 | ws-close の lookup/upsert/audit append を CLI の成功 JSON で単体検証 |
| REQ-W7 | 再起動スクリプトの dry-run または pid ファイル更新をシェルテストで検証 |
| REQ-W8 | ドキュメント上 `tt close` 呼び出しが必須手順であること（静的）。破壊的な実 close は CI 必須にしない |

### ビルド・全体検証

1. ビルド＋単体テスト（Go / 既存ユニットの回帰）:
   `scripts/process/build.sh`

2. リポジトリ／スクリプト系にテストを足した場合:
   `scripts/process/integration_test.sh --categories "repo"`  
   （カテゴリ名は実装時のテスト配置に合わせて調整。無ければ単体＋スクリプトレベルの検証で代替し、計画書で明示する）

3. agentd / web 本体を変更しない場合、agentd/web カテゴリの追加実行は必須としない。

---

## 6. 決定事項（決着）

| 項目 | 決定 |
| --- | --- |
| スキル構成 | 別スキル 2 本（pr-prepare / workspace-close） |
| 展開 | manifest 正本 + `tt prompt update`。`tt` 新サブコマンドは範囲外 |
| pr-prepare 対象 | 省略時 current |
| レビュー | Bugbot サブエージェント起動 |
| high 残存 | ユーザー許可があれば PR 可 |
| PR 作成 | 既存 create-pull-request を含む |
| close 対象 | 未指定時はユーザー確認 |
| 未マージ | 失敗終了 |
| 判断ストア | `shared/kdb/ws-close`（カテゴリ＋パス） |
| audit | 本仕様は最小 append。正式化は先送り `backlog:7ea47bfe-8198-4c76-98c0-72f33d641931` |
| 再起動 | 専用スクリプト |
| 破棄 | `tt close` |
