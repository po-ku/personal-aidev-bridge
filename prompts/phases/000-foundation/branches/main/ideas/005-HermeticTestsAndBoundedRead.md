# 005: 試験の隔離と有界読み取りの試験（004 の確かめで見つかった問題の直し）

> **関連**: 仕様 004-WebMarkdownViewer、計画 004-WebMarkdownViewer
> **参照（平文）**: 004 の実装計画の「総合判定結果」、`scripts/utils/restart_root_apps.sh`、`tests/integration/repo/restart_root_apps_test.go`、`features/web/internal/markdown/handler.go`
> **種別**: 直しの仕様（004 の確かめ `verify-and-specify-next` の結果）

## 1. 背景 (Background)

004（Web Markdown ビューア）の実装を、自分でビルド・統合テストを流し、変異（コードを壊して試験が落ちるかの確認）も行って確かめた。結果は次のとおり。

### 1.1 確かめた結果

| 要件 | 根拠 | 判定 |
| --- | --- | --- |
| REQ-M1 取得 API | 統合 `TestWebMarkdownGetAndList`、`TestWebMarkdownRejects` が通る | 満たす |
| REQ-M2 閲覧範囲の制限 | 単体・統合が通る。ルート外判定の削除、実体パスでの拡張子・除外の再検査の削除、サイズ上限のずらしは、どれも試験が落ちた | 満たす（ただし下の 1.3 は例外） |
| REQ-M3 一覧 API | 同上。symlink のスキップを消しても落ちないが、symlink は通常ファイル判定でも落ちるため等価で問題なし | 満たす |
| REQ-M4 描画 | vitest 全 176 件が通る。URL 変換を素通しにすると専用試験が落ちる | 満たす |
| REQ-M5 Mermaid | vitest と `TestWebMarkdownBundleSplit` が通る。実描画は利用者が実機で確認済み | 満たす |
| REQ-M6〜M8 入口・deep link・分離 | `build.sh`（vitest 20 ファイル / 176 件）、web 統合 14 件のうち対象 8 件（`WebMarkdown*`・`WebSkills`・`WebWorkspaces`・`WebChat`・`WebOpenFollow`）が通る | 満たす |

`scripts/process/build.sh` と、`scripts/process/integration_test.sh --categories "web" --specify "WebMarkdown|WebSkills|WebWorkspaces|WebChat|WebOpenFollow"` は、計画の記録（vitest 176 件、web 統合の通過）と一致した。

### 1.2 問題 1: `TestRestartRootApps` が実アプリを再起動し、LaunchAgents 導入済みのホストで失敗する

- `scripts/utils/restart_root_apps.sh` は、`LAUNCH_AGENTS_DIR`（既定 `$HOME/Library/LaunchAgents`）に `pab.agentd.plist` と `pab.web.plist` があると、`ROOT` を無視して `launchctl kickstart -k` を行う。
- `tests/integration/repo/restart_root_apps_test.go` は `ROOT` だけを一時ディレクトリへ向けている。
- 自分で確かめた事実: `ROOT=/tmp/xx scripts/utils/restart_root_apps.sh --dry-run` が、この環境で `launchctl kickstart -k gui/501/pab.agentd` と `pab.web` を出力した。
- 結果として `repo` カテゴリを流すと **稼働中の agentd / web が再起動される**（副作用）。さらに、スタブの pid ファイルが作られないため `starts_with_stubs` が落ち、launchd 側が成功してしまうため失敗を期待する `start_failure` も落ちる。
- 004 の実装とは無関係な既存の欠陥だが、004 の総合判定が条件付きになった原因であり、利用者が全体検証を安全に流せない。

### 1.3 問題 2: 有界読み取りの試験が無い（変異が生き残る）

- `features/web/internal/markdown/handler.go` は、`Resolve` の後に肥大したファイルでもメモリを使い切らないよう `io.ReadAll(io.LimitReader(f, MaxFileBytes+1))` で読み、超過なら 413 を返す。
- `Resolve` がサイズ超過を先に弾くため、この経路を通る試験が無い。自分で `LimitReader` を外して `markdown` パッケージの試験を流したところ **全部通った**（変異が生き残った）。防御が壊れても気づけない。

### 1.4 判断できない・扱わないもの

- **Mermaid の実描画**: 004 の計画は「未確認」と記録しているが、利用者が実機で確認済み。計画の文面は古い（本仕様では直さない。扱いは「この仕様で決めないこと」）。
- **MO1〜MO5**（目次・自動更新・md 相対リンク遷移・シンタックスハイライト・相対画像配信）は 004 で任意要件として未実装。本仕様では扱わない。
- **deep link がログインでクエリを失う**: 既存の session deep link と同じ制約で、004 で明記済み。本仕様では扱わない。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-M1: `TestRestartRootApps` をホストの LaunchAgents から隔離する**
  - 試験は、実行するホストに LaunchAgents が導入されているかどうかに関わらず、**稼働中の agentd / web に一切触れない**こと（`launchctl` を呼ばない）。
  - 試験の 3 つのサブテスト（`dry_run`、`starts_with_stubs`、`start_failure`）は、LaunchAgents が導入済みのホストでも未導入のホストでも同じ結果になる。
  - `scripts/utils/restart_root_apps.sh` の本番の挙動（LaunchAgents があれば launchd 経由で再起動する）は変えない。 — `backlog:29e32cd7-fa52-4679-9525-d25c95cc1e88`（仮の決定）
- **REQ-M2: launchd 分岐の試験を追加する**
  - 偽の plist と、`PATH` の先頭に置いた偽の `launchctl` を使い、LaunchAgents がある場合に **`kickstart -k` が `pab.agentd` と `pab.web` に対して呼ばれる**ことを、実アプリに触れずに確かめる。
  - 偽の `launchctl` が pid を返さない場合は、スクリプトが失敗終了する（`launchd job not running`）ことも確かめる。
- **REQ-M3: 有界読み取りを試験する**
  - `Resolve` を通過した後にファイルが `MaxFileBytes` を超えて肥大した状況を再現し、ハンドラが 413 を返すことを確かめる試験を足す。
  - `io.LimitReader` を取り除くと、その試験が落ちる（試験が効いている）こと。
  - 製品の公開 API・応答の形・既存の状態コードは変えない。試験のための継ぎ目は未エクスポートに留める。 — `backlog:e3ca478c-ad12-42e9-9d77-bf9eb642fdd9`（仮の決定）

### 2.2 任意要件 (Nice to Have)

- **REQ-O1**: `repo` カテゴリの試験が、実行前後で稼働中の `pab.agentd` / `pab.web` の pid を変えないことを確かめる、保護の試験（LaunchAgents が導入済みのホストのみ意味を持つため、無い環境では自動で成功扱いにしてよい）。

### 2.3 この仕様で決めないこと

- 004 の実装計画の「総合判定結果」の文面更新（Mermaid の確認済みの反映）。計画の書き換えは別の操作とし、必要なら利用者が指示する。
- 004 の既存 backlog 3 件（`WebMdViewer-Scope`、`WebMdViewer-MermaidBundle`、`WebMdViewer-RawHtmlPolicy`）の解決。いずれも未確認のまま残り、確認は利用者の判断を待つ。
- MO1〜MO5、deep link のログイン後のクエリ保持、E2E 基盤。

---

## 3. 実現方針 (Implementation Approach)

### 3.1 REQ-M1（隔離）

- 試験の子プロセスの環境に、空の一時ディレクトリを指す `LAUNCH_AGENTS_DIR` を渡す（スクリプトは既にこの環境変数で上書きできる）。3 つのサブテストすべてに適用する共通ヘルパーにし、環境の組み立てを 1 か所にまとめる。
- スクリプトの修正は行わない。`ROOT` 上書き時に launchd 分岐を無効にする案は、本番の使い方が変わる恐れがあるため採らない（backlog に残した）。

### 3.2 REQ-M2（launchd 分岐の試験）

- 一時ディレクトリに `pab.agentd.plist` と `pab.web.plist` を作り、`LAUNCH_AGENTS_DIR` をそこへ向ける。
- 一時ディレクトリの `bin/launchctl`（実行可能なスクリプト）を `PATH` の先頭に置き、呼ばれた引数をファイルに追記する。`list <job>` には `"PID" = 12345;` の行を返す（成功ケース）／何も返さない（失敗ケース）。
- 期待は、記録された引数に `kickstart -k gui/<uid>/pab.agentd` と `.../pab.web` が含まれること、および失敗ケースの終了コードが 0 でないこと。

### 3.3 REQ-M3（有界読み取り）

- `handler.go` に、`Resolve` 相当の関数を差し替えられる未エクスポートの継ぎ目を設ける（`NewHandler` の署名と既定の振る舞いは変えない）。
- 試験では、差し替えた関数が `MaxFileBytes` 超のファイルの `Target`（`Size` は小さく申告）を返すようにして、`Resolve` 通過後の肥大を再現する。期待は 413。
- 確認のための変異（`LimitReader` を外す）で試験が落ちることを、実装時に一度確かめて報告に残す。

```mermaid
flowchart LR
  A[GET /api/web/markdown] --> B[resolve 関数]
  B -- 既定: Resolve --> C{サイズ検査}
  C -- 超過 --> X[413]
  C -- 通過 --> D[io.LimitReader で読む]
  D -- 実読み取りが上限超 --> X
  D -- 上限内 --> E[200 JSON]
```

---

## 4. 検証シナリオ (Verification Scenarios)

1. LaunchAgents が導入済みのホスト（利用者の Mac）で、`pab.agentd` と `pab.web` の pid を控える。
2. `scripts/process/integration_test.sh --categories "repo" --specify "RestartRootApps"` を実行する。3 つのサブテストと launchd 分岐の試験がすべて通る。
3. 実行後に `pab.agentd` と `pab.web` の pid を見て、実行前と同じである（再起動されていない）。
4. LaunchAgents を使えない環境（`LAUNCH_AGENTS_DIR` を空にした状態）でも、同じ試験が同じ結果になる。
5. `features/web/internal/markdown/handler.go` の `io.LimitReader` を一時的に外すと、有界読み取りの試験が落ちる（確認後に元へ戻す。コミットしない）。
6. 004 のビルドと統合テスト（web）が、変更前と同じ件数で通る（回帰なし）。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証 | 場所 |
| --- | --- | --- |
| REQ-M1 | 3 サブテストが LaunchAgents の有無に依らず通り、実アプリに触れない | `tests/integration/repo/restart_root_apps_test.go` |
| REQ-M2 | 偽 `launchctl` で `kickstart -k` が両ジョブに呼ばれる。pid が無いと失敗終了する | 同上（新サブテスト） |
| REQ-M3 | `Resolve` 通過後の肥大で 413 | `features/web/internal/markdown/handler_test.go` |
| REQ-O1 | 再起動されないことを pid で確認（任意） | `tests/integration/repo/` |

### ビルド・全体検証

1. ビルド＋単体テスト（REQ-M3 の単体試験を含む）:

   ```
   scripts/process/build.sh
   ```

2. 再起動スクリプトの試験（REQ-M1・M2。この変更後は実アプリに触れない）:

   ```
   scripts/process/integration_test.sh --categories "repo" --specify "RestartRootApps"
   ```

3. `workspace-close` スキルと README の試験が同じスクリプトを文面で参照するため、回帰を確認する:

   ```
   scripts/process/integration_test.sh --categories "repo" --specify "SkillsWorkspaceClose|ReadmeOnboarding"
   ```

4. 004 の回帰（web）:

   ```
   scripts/process/integration_test.sh --categories "web" --specify "WebMarkdown|WebSkills|WebWorkspaces|WebChat|WebOpenFollow"
   ```

> [!NOTE]
> 手順 2・3 は、この仕様の実装前に流すと稼働中の agentd / web を再起動する。実装前の「レッド」の確認が必要な場合は、`LAUNCH_AGENTS_DIR` を空にした状態で確かめるか、`tmp/` 配下の worktree で行う。
