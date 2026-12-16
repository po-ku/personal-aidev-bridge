# 005-HermeticTestsAndBoundedRead

> **Source Specification**: [005-HermeticTestsAndBoundedRead.md](prompts/phases/000-foundation/branches/main/ideas/005-HermeticTestsAndBoundedRead.md)

## Goal Description

004 の確かめで見つかった 2 つの問題を、製品の振る舞いを変えずに直す。

1. `tests/integration/repo/restart_root_apps_test.go` の `TestRestartRootApps` が、LaunchAgents 導入済みのホストで実アプリを `launchctl kickstart` し、失敗する。試験を `LAUNCH_AGENTS_DIR` の隔離と偽 `launchctl` で実ホストから切り離し、launchd 分岐の試験を足す。
2. `features/web/internal/markdown/handler.go` の有界読み取り（`io.LimitReader`）を試験する経路が無い。ファイルを開く処理を差し替える未エクスポートの継ぎ目を設け、肥大したファイルでも読み取りが上限で止まり 413 になることを試験する。

## User Review Required

None.

> 実装方針の補足（仕様 §3.3 との差）: 仕様は継ぎ目を「`Resolve` 相当の関数の差し替え」と書いたが、`Resolve` の戻り値を差し替えても、実際のファイルが `MaxFileBytes` 超なら `len(data) > MaxFileBytes` の検査だけで 413 になるため、`io.LimitReader` を外した変異を検出できない（要件 REQ-M3 の「`LimitReader` を取り除くと試験が落ちる」を満たせない）。そこで継ぎ目を「ファイルを開く関数」にし、無限に続く読み取りを返す偽の実装で上限停止を検証する。公開 API・応答・状態コードは変えない。仕様書は変更しない。backlog `backlog:e3ca478c-ad12-42e9-9d77-bf9eb642fdd9` の履歴に、この具体化を追記する。

## Requirement Traceability

> **Traceability Check**: 仕様 005 の要件と、この計画の対応。

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-M1: `TestRestartRootApps` をホストの LaunchAgents から隔離する。実アプリに触れない（`launchctl` を呼ばない）。3 サブテストはホストに依らず同じ結果。スクリプトの本番の挙動は変えない | Proposed Changes > `tests/integration/repo/restart_root_apps_test.go`（`restartEnv` ヘルパー、3 サブテストへ適用、`launchctl` 呼び出しの罠） |
| REQ-M2: 偽 plist と偽 `launchctl` で launchd 分岐の `kickstart -k` を両ジョブに対して確かめる。pid が無いと失敗終了する | 同上（新サブテスト `launchd_dry_run`、`launchd_kickstarts_both_jobs`、`launchd_job_not_running`） |
| REQ-M3: `Resolve` 通過後の肥大を再現し 413。`LimitReader` を外すと試験が落ちる。公開 API は変えない | Proposed Changes > `features/web/internal/markdown/handler_test.go`、`handler.go`（未エクスポートの `openFile` 継ぎ目） |
| REQ-O1（任意）: 実行前後で `pab.agentd` / `pab.web` の pid が変わらないことの確認 | **この計画では実装しない。** 理由: 全サブテストで `PATH` 先頭に偽 `launchctl` を置き、呼ばれたら失敗する罠にするため、実 `launchctl` は物理的に呼べない。pid の確認は、導入済みホスト限定の保護を重ねるだけで、保護の意味が重なる。検証シナリオ 3 は、再現手順レポートで手作業の確認として行う |
| 検証シナリオ 1〜6 | Verification Plan（自動）と、再現手順レポート（シナリオ 1・3・5 の手作業部分） |
| 決めないこと（004 計画の文面更新、backlog 3 件の解決、MO1〜MO5 など） | 扱わない（文面更新は別途 004 計画に反映済み） |

## Proposed Changes

依存関係順（試験 → 継ぎ目 → ヘルパー）。`_test.go` を先に書く。

### features/web（有界読み取り）

#### [MODIFY] [handler_test.go](features/web/internal/markdown/handler_test.go)
*   **Description**: 有界読み取りの試験を追加する（実装より前に書き、レッドを確認する）。
*   **Technical Design**:
    ```go
    // endlessReader yields 'a' forever and fails once it has produced limit bytes,
    // so an unbounded io.ReadAll terminates with an error instead of exhausting memory.
    type endlessReader struct {
        read  int64
        limit int64 // hard stop (error) after this many bytes
    }
    func (r *endlessReader) Read(p []byte) (int, error)  // fills p with 'a'; returns errEndless once read >= limit
    func (r *endlessReader) Close() error

    func TestHandler_BoundedRead(t *testing.T)
    ```
*   **Logic**:
    *   `root, _ := newRoot(t)`、`a.md` は小さな実ファイル（`Resolve` が通る）。
    *   `er := &endlessReader{limit: MaxFileBytes * 4}`。ハンドラは `newHandlerWith(registered, func(string) (io.ReadCloser, error) { return er, nil })` で作る（`newHandler` は既存ヘルパー名なので、継ぎ目付きの生成は製品側 `newHandlerWith` を直接使う）。
    *   `GET /api/web/markdown?work_dir=<root>&path=a.md` を `httptest` で呼ぶ。
    *   期待: status 413、`er.read <= MaxFileBytes+1`（上限+1 バイトで止まる）、本文に絶対パスや読み取った内容が出ない（`ErrTooLarge` の固定文のみ）。
    *   `LimitReader` を外すと、`er.read` が `MaxFileBytes*4` まで進み `errEndless` が返って 500 になるため、status と `read` の両方の断言で落ちる。
    *   別ケース `TestHandler_OpenError`: 継ぎ目が `os.ErrNotExist` を返すと 404、その他のエラーは 500 になる（`writeError` の対応）。

#### [MODIFY] [handler.go](features/web/internal/markdown/handler.go)
*   **Description**: ファイルを開く処理を差し替えられる未エクスポートの継ぎ目を設ける。`NewHandler` の署名と既定の振る舞いは変えない。
*   **Technical Design**:
    ```go
    // openFunc opens the resolved absolute path for reading. It is a test seam;
    // production uses os.Open.
    type openFunc func(abs string) (io.ReadCloser, error)

    func NewHandler(registered RegisteredFunc) http.Handler {
        return newHandlerWith(registered, func(abs string) (io.ReadCloser, error) { return os.Open(abs) })
    }

    func newHandlerWith(registered RegisteredFunc, open openFunc) http.Handler // 現在の NewHandler の本体

    func serveFile(w http.ResponseWriter, open openFunc, workDir, rel string)
    ```
*   **Logic**:
    *   現在の `NewHandler` の本体を `newHandlerWith` に移し、`serveFile` に `open` を渡す。
    *   `serveFile` は `os.Open(t.Abs)` を `open(t.Abs)` に置き換える。それ以外（`io.ReadAll(io.LimitReader(f, MaxFileBytes+1))`、`len(data) > MaxFileBytes` で `ErrTooLarge`）は変えない。
    *   `os.Open` が返す `*os.File` は `io.ReadCloser` を満たす。`open` が返すエラーは従来どおり `writeError` へ渡す。

### tests/integration/repo（再起動スクリプトの試験）

#### [MODIFY] [restart_root_apps_test.go](tests/integration/repo/restart_root_apps_test.go)
*   **Description**: 3 サブテストをホストの LaunchAgents から隔離し、偽 `launchctl` の罠を入れる。launchd 分岐の試験を 3 つ足す。
*   **Technical Design**:
    ```go
    // restartEnv builds the environment for restart_root_apps.sh so it can never touch the host's launchd:
    //   ROOT                 = root
    //   LAUNCH_AGENTS_DIR    = launchAgentsDir (an empty temp dir unless the test installs fake plists)
    //   PATH                 = <fakeBin>:$PATH   (fakeBin/launchctl is a recording stub)
    //   FAKE_LAUNCHCTL_LOG   = <logPath>
    //   FAKE_LAUNCHCTL_PID   = pid ("" = job not running)
    type restartEnv struct {
        root, launchAgentsDir, logPath string
    }
    func newRestartEnv(t *testing.T, root string, installPlists bool, fakePID string) restartEnv
    func (e restartEnv) environ() []string
    func (e restartEnv) launchctlCalls(t *testing.T) []string // lines of FAKE_LAUNCHCTL_LOG; empty if the file does not exist
    ```
    ```bash
    #!/usr/bin/env bash
    # fake launchctl (written by the test into <tmp>/fakebin/launchctl, mode 0755)
    echo "$@" >> "$FAKE_LAUNCHCTL_LOG"
    case "${1:-}" in
      list)
        if [[ -n "${FAKE_LAUNCHCTL_PID:-}" ]]; then
          printf '{\n\t"PID" = %s;\n};\n' "$FAKE_LAUNCHCTL_PID"
        fi
        ;;
    esac
    exit 0
    ```
*   **Logic**:
    *   既存 3 サブテスト（`dry_run`、`starts_with_stubs`、`start_failure`）: `cmd.Env = newRestartEnv(t, root, false, "").environ()`。実行後に `launchctlCalls` が空であることを断言する（罠: LaunchAgents があるホストで隔離が外れると、偽 `launchctl` が呼ばれて落ちる。実 `launchctl` には届かない）。
    *   `launchd_dry_run`: `installPlists=true`。`--dry-run` の出力に `launchctl kickstart -k gui/<uid>/pab.agentd` と `.../pab.web` が含まれ、`launchctlCalls` は空。
    *   `launchd_kickstarts_both_jobs`: `installPlists=true`、`fakePID="12345"`。終了コード 0、標準出力に `"ok":true`・`"agentd_pid":12345`・`"web_pid":12345`。`launchctlCalls` に `kickstart -k gui/<uid>/pab.agentd` と `kickstart -k gui/<uid>/pab.web` がこの順で含まれ、`list pab.agentd` / `list pab.web` も呼ばれる。`<uid>` は `os.Getuid()`。
    *   `launchd_job_not_running`: `installPlists=true`、`fakePID=""`。終了コードが 0 でなく、標準エラーに `launchd job not running`。`kickstart` は 2 回呼ばれている。
    *   `newRestartEnv` は `t.TempDir()` に `fakebin/launchctl` と `launchctl.log` の置き場を作り、`installPlists` のときは `LAUNCH_AGENTS_DIR` に空の `pab.agentd.plist` と `pab.web.plist` を作る（中身は使われず、存在だけが分岐条件）。
    *   `exec.Command` の環境は `append(os.Environ(), ...)` ではなく `environ()` が返す値を使う。`environ()` は `os.Environ()` に上のキーを後ろへ足す（`os/exec` は重複キーの最後を採用する）。`PATH` は `fakeBin + string(os.PathListSeparator) + os.Getenv("PATH")`。

## Step-by-Step Implementation Guide

1.  **試験を先に書く（有界読み取り）**:
    *   Edit `features/web/internal/markdown/handler_test.go`: `endlessReader`、`TestHandler_BoundedRead`、`TestHandler_OpenError` を追加する。`newHandlerWith` が未定義のためコンパイルで落ちる（レッド 1）。
2.  **継ぎ目を実装する**:
    *   Edit `features/web/internal/markdown/handler.go`: `openFunc`、`newHandlerWith` を導入し、`serveFile` が `open` を使うようにする。`NewHandler` は `os.Open` を渡す。単体試験がグリーンになることを確認する。
3.  **変異で試験の効きを確かめる**:
    *   `tmp/` 配下の git worktree で `io.LimitReader` を外し、`TestHandler_BoundedRead` が落ちることを確認する。元の作業ツリーは変えない。結果を総合判定に記録する。
4.  **試験を先に書く（再起動スクリプト）**:
    *   Edit `tests/integration/repo/restart_root_apps_test.go`: `restartEnv` と偽 `launchctl` を追加し、既存 3 サブテストに `launchctlCalls` の空断言を入れる。ただしこの時点では `LAUNCH_AGENTS_DIR` を上書きしない（`environ()` に `LAUNCH_AGENTS_DIR` を含めない暫定版）。LaunchAgents 導入済みのこのホストで、偽 `launchctl` の罠が呼ばれて落ちる（レッド 2。偽 `launchctl` が `PATH` 先頭にあるため、実アプリには触れない）。
    *   同時に、launchd 分岐の 3 サブテストを追加する（`LAUNCH_AGENTS_DIR` を偽 plist の場所へ向けるため、暫定版でもグリーンになる。既存の `restart_root_apps.sh` の挙動を固定する特性化試験）。
5.  **隔離を入れる**:
    *   `environ()` に `LAUNCH_AGENTS_DIR=<launchAgentsDir>` を加え、3 サブテストがグリーンになることを確認する（グリーン 2）。
6.  **全体検証と総合判定**:
    *   Verification Plan を実行し、`testing-rules` §9 の総合判定を本計画書に追記する。実行前後の `pab.agentd` / `pab.web` の pid が変わらないことも記録する。
7.  **遠方知識の記録**:
    *   コミット後、`record-far-knowledge` の判定を行う（試験は実ホストの launchd に触れない、という規約）。

## Verification Plan

### Automated Verification

1.  **Build & Unit Tests**:
    ```bash
    ./scripts/process/build.sh
    ```
    *   **Log Verification**: Go 単体で `TestHandler_BoundedRead`・`TestHandler_OpenError` を含む `internal/markdown` が PASS。vitest は 20 ファイル / 176 件のまま。

2.  **Integration Tests（再起動スクリプト。この変更後は実アプリに触れない）**:
    ```bash
    ./scripts/process/integration_test.sh --categories "repo" --specify "RestartRootApps"
    ```
    *   **Log Verification**: `TestRestartRootApps/dry_run`、`starts_with_stubs`、`start_failure`、`launchd_dry_run`、`launchd_kickstarts_both_jobs`、`launchd_job_not_running` がすべて PASS。実行前後の `pab.agentd` / `pab.web` の pid が同じ。

3.  **スクリプトを文面で参照する試験の回帰**:
    ```bash
    ./scripts/process/integration_test.sh --categories "repo" --specify "SkillsWorkspaceClose|ReadmeOnboarding"
    ```

4.  **004 の回帰（web）**:
    ```bash
    ./scripts/process/integration_test.sh --categories "web" --specify "WebMarkdown|WebSkills|WebWorkspaces|WebChat|WebOpenFollow"
    ```
    *   **Log Verification**: 8 件が PASS（変更前と同じ）。

5.  **E2E Tests**:
    *   不要。ブラウザの画面や API の公開仕様を変えず、変更は試験コードと未エクスポートの継ぎ目だけのため。`tests/integration/repo` の試験が、実プロセス（スクリプト）を実行して検証する統合試験にあたる。

### テスト項目設計のセルフレビュー（testing-rules §8）

1.  **ボトムアップ順序**: ① `markdown` 単体（継ぎ目、有界読み取り）→ ② `repo` 統合（スクリプトの 3 + 3 サブテスト）→ ③ web 統合の回帰、の順で、下位がグリーンでない限り上位に意味が無い構造にする。
2.  **観点**: 有界読み取りは「読み取り量の上限」「状態コード」「情報漏れなし」「開く失敗の 404/500」を断言する。再起動スクリプトは「launchd なし（本体）」「launchd あり（dry-run、成功、pid なし）」「実 `launchctl` を呼ばない」を網羅する。
3.  **迂回排除**: 偽 `launchctl` は `PATH` 先頭で実物より先に解決され、呼び出しを `FAKE_LAUNCHCTL_LOG` に残す。呼び出しが無いことの断言（罠）と、あることの断言（launchd 分岐）の両方がある。継ぎ目の偽は `io.ReadCloser` だけを差し替え、`Resolve`・ステータス写像・`LimitReader`・サイズ検査は実物を通る。
4.  **依存関係**: 継ぎ目の実装（Step 2）は試験（Step 1）より後。隔離（Step 5）は罠のレッド（Step 4）より後。

### 総合判定プロセス（testing-rules §9）

全試験の完了後、スキップ・部分エラー・迂回・設定の誤適用・順序依存・カバレッジ・外部状態を点検し、本節の下に **総合判定結果** を追記する。判定は機械的に ✅ としない。レッド記録（Step 1・4 の失敗の理由）、LimitReader 変異の結果、実行前後の pid を含める。

### 総合判定結果

**判定**: ✅ 確認完了（任意要件 REQ-O1 は計画どおり未実装）

#### レッド記録（TDD）
| 対象 | 先に書いた試験 | 失敗の理由（実装前） |
|------|----------------|----------------------|
| `internal/markdown` 有界読み取り | `TestHandler_BoundedRead`、`TestHandler_OpenError` | `undefined: newHandlerWith`（継ぎ目がまだ無い。コンパイルで失敗） |
| 再起動スクリプトの隔離 | 既存 3 サブテストへ `launchctl` 呼び出しの罠を追加し、`LAUNCH_AGENTS_DIR` の上書きを外した暫定版 | `starts_with_stubs`・`start_failure` が FAIL。偽 `launchctl` に `kickstart -k gui/501/pab.agentd` ほか 4 件が記録された（ホストの LaunchAgents を見てしまうため）。偽 `launchctl` を `PATH` 先頭に置いたので、実アプリには触れていない |
| launchd 分岐 | `launchd_dry_run`、`launchd_kickstarts_both_jobs`、`launchd_job_not_running` | レッドなし。既存スクリプトの挙動を固定する特性化試験のため、書いた時点で PASS（計画で明記済み） |

#### テスト結果サマリ
- `./scripts/process/build.sh` PASS（Go 単体: `internal/markdown` を含む全 PASS、vitest 20 ファイル / 176 件）
- `integration_test.sh --categories "repo" --specify "RestartRootApps"` PASS（6 サブテスト）
- `integration_test.sh --categories "repo" --specify "SkillsWorkspaceClose|ReadmeOnboarding"` PASS
- `integration_test.sh --categories "web" --specify "WebMarkdown|WebSkills|WebWorkspaces|WebChat|WebOpenFollow"` PASS（8 件。変更前と同じ）
- 実行の前後で `pab.agentd`=17358、`pab.web`=17360 のまま（再起動されていない）
- `t.Skip` なし
- 変異: `tmp/` の worktree で `io.LimitReader` を外すと `TestHandler_BoundedRead` が `status = 500, want 413` で FAIL（検出できた）

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | なし |
| 2 | 部分的なエラー | ✅ | 失敗ログの見落としなし |
| 3 | 迂回処理による偽成功 | ✅ | 偽 `launchctl` は `PATH` 先頭で呼び出しを記録し、「呼ばれない」断言と「両ジョブに呼ばれる」断言の両方がある。継ぎ目の偽は `io.ReadCloser` だけで、`Resolve`・状態写像・`LimitReader`・サイズ検査は実物を通る |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | 隔離は `LAUNCH_AGENTS_DIR` と `PATH`。レッド（上書き無し）とグリーン（上書き有り）の両方を実機で確認 |
| 5 | テスト間の依存・順序 | ⚠️→✅ | 既存の `starts_with_stubs` に **負荷依存の競合**があった（下記）。待ち合わせを入れて修正し、ビルドと vitest を同時に流す負荷下でも通ることを確認 |
| 6 | カバレッジの妥当性 | ✅ | REQ-M1〜M3 と検証シナリオ 1〜6 を自動検証。シナリオ 1・3 の pid 確認は再現手順で手作業実施 |
| 7 | 外部システムの状態 | ✅ | 実行で稼働中の agentd/web は再起動されない（pid 不変） |

#### 実装中に分かったこと（計画との差）
- **継ぎ目は `openFunc`**: 計画の補足どおり、仕様 §3.3 の「`Resolve` の差し替え」ではなく「ファイルを開く関数」の差し替えにした（`Resolve` の差し替えでは `LimitReader` の変異を検出できないため）。backlog `e3ca478c-ad12-42e9-9d77-bf9eb642fdd9` の履歴に追記済み。
- **小さな振る舞いの修正**: `writeError` が `os.ErrNotExist` を 404 に写像するようにした。従来は `Resolve` 通過後〜`open` までにファイルが消えると 500 だった。`TestHandler_OpenError/not_exist` が固定している。それ以外の公開 API・応答は不変。
- **既存試験の競合の修正**: ビルド等の負荷が高いと、スタブ web が `web_env_seen` を書く前にテストが読み、`starts_with_stubs` が落ちた（ビルドを並行させた負荷下で 3/40 回再現）。`waitForFile`（最大 5 秒のポーリング）で直し、負荷下で 50 回 + 全体 15 回 PASS を確認した。
- **未解明の 1 件**: 実装中に `restart: exit status 1`（出力なし）で `starts_with_stubs` が 1 回だけ落ちた。同じ負荷下の再現試験（xtrace 付き 80 回を含む）では再現しなかった。前項の競合と同じ負荷が原因の可能性が高いが、確証は無い。再発したら調査する。

## Documentation

*   `prompts/specifications` 以下に、この変更で影響を受ける既存の仕様書は無い（試験コードと未エクスポートの継ぎ目のみ。公開 API・設定・手順は不変）。更新なし。
*   `README.md` の「Markdown ビューア」の説明は、API・振る舞いが不変のため更新しない。
*   far-knowledge: 実装コミット後に `record-far-knowledge` を判定する（候補: 「再起動・launchd に触れるスクリプトの試験は、`LAUNCH_AGENTS_DIR` の隔離と偽 `launchctl` の罠で実ホストから切り離す」）。
