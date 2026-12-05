# 000-ModuleAndDirectoryArchitecture Part1: 基盤と Cursor アダプタ

> **Source Specification**: [000-ModuleAndDirectoryArchitecture.md](../ideas/000-ModuleAndDirectoryArchitecture.md)
>
> **Series**: Part1（基盤・Cursor アダプタ） → Part2（agentd・ワークスペース破棄） → Part3（web・SPA）
> 3 つの Part はすべて作成済み。レビューは 3 つまとめて行い、承認後に Part1 から順に実装する。

## Goal Description

次の 2 つを作る。

1. Go マルチモジュールの土台（ルート `go.mod`、`tests/go.mod`、`.gitignore`、`build.sh` / `integration_test.sh` の拡張）。
2. Cursor Headless CLI アダプタ `shared/libs/go/codingagent/cursor`。`arctic-tern` の `codingagent.Register("cursor", ...)` に登録し、`agent -p --output-format stream-json` の出力を `codingagent.StreamEvent` に変換する。

Part1 では `features/agentd` や `features/web` の中身は作らない（Part2・Part3）。

## User Review Required

1. **stream-json の実出力の採取（Step 0、ゲート）**: `stream-json` の行の形は、実際に `agent -p` を 1 回実行して採取するまで確定できない。採取にはログイン済みの Cursor アカウントで API を 1 回呼ぶ。**承認済み**。採取した出力は `shared/libs/go/codingagent/cursor/testdata/stream/` に保存し、マッピング表（Step 5）はこれを基に確定する。
2. **権限マッピング（sandbox_mode → CLI フラグ）**: **決定（Step 0 の採取後に改定）**。当初案の `--sandbox enabled` は、このホストで sandbox が起動せず exit 1 になったため使えない（stderr は `error_sandbox_unavailable.stderr`）。採取で確かめた結果は次のとおり。
   | arctic-tern の sandbox_mode | 渡すフラグ | 意味（採取で確認） |
   | --- | --- | --- |
   | `read-only`（既定。空も含む） | `--mode ask` | 編集を拒否する（`ask_refusal.jsonl`） |
   | `workspace-write` | （フラグなし） | CLI の既定権限で編集できる（`tool_edit.jsonl`） |
   | `danger-full-access` | `--force` | 確認なしで全コマンドを許可する |
   `--trust` は、新規の作業ディレクトリでも確認が出なかったため付けない。`--` は message を読ませない用途で `-- "<text>"` の形を採取で確認済み。
3. **`arctic-tern` の固定バージョン**: **決定**。commit `5909803b2a215cf81f48e436ab01f7f6c8697b82`（main HEAD、PR #74 のマージ）に固定する。`require github.com/axsh/arctic-tern v0.2.17-0.20261130002458-5909803b2a21`。
4. **`.gitignore` と `tmp/` の扱い**: 仕様書は「`tmp/` は `.gitignore` 対象」と書いているが、現状では **`tmp/dist/` の 5 ファイルが Git に追跡されており、`.gitignore` に `tmp/` は無い**（`git check-ignore` で無視されないことを確認済み）。選択肢は次のどちらか。
   - (a) `tmp/` を `.gitignore` に追加し、`git rm -r --cached tmp/` で追跡を外す（生成物扱い）。
   - (b) `tmp/` は追跡したまま、`.gitignore` に `bin/` のみ追加する。
   **決定: (a) を採用。** `tmp/` を `.gitignore` に追加し、`git rm -r --cached tmp/` で追跡を外した（ファイルはディスクに残る）。
5. **テストの配置**: 仕様書の表は `tests/*_test.go` と書いたが、プロジェクトの testing-rules は `tests/integration/<category>/` を正としている。本計画は testing-rules に合わせる。
6. **共有ライブラリの先送り**: 仕様書 REQ-M3 の `shared/libs/go/logger`、`bridgeconfig`、`notify` は Part1〜3 では作らない（後述のトレーサビリティ参照）。`arctic-tern` の `logger` を直接使う。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-M1 ルートモジュール `github.com/po-ku/personal-aidev-bridge` と `tests/go.mod` | Proposed Changes > 1 `go.mod`、> 2 `tests/go.mod` |
| REQ-M1 `features/web/go.mod` の仮モジュールパス是正 | Part3 > Proposed Changes > 1 |
| REQ-M3 依存方向の一方向化（features → shared の逆依存禁止） | Proposed Changes > 6 `tests/integration/repo/module_layout_test.go` |
| REQ-M4 Cursor アダプタ（`shared/libs/go/codingagent/cursor`、`init()` で登録、CLI 不在時はスキップ） | Proposed Changes > 4〜8、Step 4〜6 |
| REQ-M6 `bin/`・`tmp/` の ignore | Proposed Changes > 3 `.gitignore`（User Review 4） |
| REQ-M7 `build.sh` のルートモジュール対応と単一バイナリ出力 | Proposed Changes > 9 `scripts/process/build.sh` |
| REQ-M7 `integration_test.sh` の `--categories` | Proposed Changes > 10 `scripts/process/integration_test.sh` |
| REQ-M2 `agentd` / `web` の起動 | Part2（agentd）、Part3（web） |
| REQ-M5 React SPA と `embed` | Part3 |
| REQ-W1〜W4 ワークスペース切替・分離・継続・破棄 | Part2（API）、Part3（UI） |
| REQ-W5 対象ワークスペースの登録 | 先送り（`backlog:5ded9480-a52f-43b7-a0bf-aff566caa175`）。Part3 は絶対パスの直接入力で代用 |
| REQ-O1 Slack 連携 | 先送り（将来拡張枠） |
| REQ-O2 起動スクリプト `scripts/dev/` | 先送り |
| 共有 `logger` / `bridgeconfig` / `notify` | 先送り。ログは `arctic-tern/shared/libs/go/logger` を使い、設定は各 feature の `internal/config` に置く（YAGNI。複数 feature で重複が出た時点で共有化する） |
| 仕様書 3.4a Cursor CLI への `--workspace` 指定 | Proposed Changes > 5 `args.go` |

## Proposed Changes

### 基盤（リポジトリ直下）

#### 1. [NEW] `go.mod`
*   **Description**: ルートモジュール。`shared/libs/go/...` の共有パッケージを管理する。
*   **Technical Design**:
    ```go
    // go.mod (full content)
    module github.com/po-ku/personal-aidev-bridge

    go 1.27.0

    require (
        github.com/axsh/arctic-tern v0.0.0-00010101000000-000000000000 // replaced in Step 2 with the pinned commit
    )

    replace github.com/maximhq/bifrost/core => github.com/axsh/bifrost/core v0.0.0-20260907025407-e05e7f8ca72a
    ```
    *   `arctic-tern` の `require` 行は Step 2 の `go get` で正しいバージョンに書き換える（手書きしない）。
    *   `replace github.com/maximhq/bifrost/core` は `arctic-tern/go.mod` と同じ値を写す。Go の仕様上、依存先の `replace` は伝播しないため、直接の依存先が使う `replace` を明示する。
*   **Logic**:
    *   `go mod tidy` で `go.sum` を生成する。
    *   Go ツールチェーンは `go 1.27.0` を要求する（`backlog:9fbd489b-1649-48bc-a6fe-14740f49a88f` で追跡中）。ローカルの go は 1.26.5 のため、`GOTOOLCHAIN=auto` での自動取得が必要。取得できない場合は Step 2 で止めて報告する。

#### 2. [NEW] `tests/go.mod`
*   **Description**: 統合テスト専用モジュール。`scripts/process/integration_test.sh` が存在を前提とする。
*   **Technical Design**:
    ```go
    module github.com/po-ku/personal-aidev-bridge/tests

    go 1.27.0

    require github.com/po-ku/personal-aidev-bridge v0.0.0

    replace github.com/po-ku/personal-aidev-bridge => ../
    ```
    *   テストが `arctic-tern` を直接使う場合は、Part2 で `require` を追加する。
*   **Logic**: `tests/integration/<category>/` 配下の `_test.go` を `go test ./integration/...` で実行する（Step 9 の `integration_test.sh` が呼ぶ）。

#### 3. [MODIFY] [.gitignore](../../../../../../.gitignore)
*   **Description**: `bin/`・`tmp/` を追跡対象外にし、Web 側のビルド成果物を無視する。User Review 4 の (a) を前提とする。
*   **Technical Design**（追記。既存の `work/*` と `prompts/phases/*/branches/*/_runs/` は残す）:
    ```gitignore
    # Build outputs (Part1)
    bin/
    tmp/

    # Web SPA build output and dependencies (Part3)
    features/web/web/dist/*
    !features/web/web/dist/.gitkeep
    features/web/web/node_modules/
    ```
*   **Logic**: `git rm -r --cached tmp/` を Step 1 で実行し、`tmp/dist/` の追跡を外す（User Review 4(a)）。ファイル本体はディスクに残す。

#### 4. [NEW] `shared/libs/go/codingagent/cursor/init.go`
*   **Description**: `arctic-tern` のレジストリへ `cursor` を登録する。`features/agentd` がブランクインポートすると有効になる。
*   **Technical Design**:
    ```go
    package cursor

    import (
        "os/exec"

        "github.com/axsh/arctic-tern/shared/libs/go/codingagent"
    )

    const agentName = "cursor"

    func init() {
        codingagent.Register(agentName, func(cfg *codingagent.AdapterConfig) (codingagent.CodingAgent, error) {
            path, ok := lookupCLI()
            if !ok {
                return nil, nil // Cursor CLI not installed: skip silently (arctic-tern contract)
            }
            return New(cfg, path), nil
        })
    }

    // lookupCLI returns the first of "agent" and "cursor-agent" found on PATH.
    func lookupCLI() (string, bool) {
        for _, name := range []string{"agent", "cursor-agent"} {
            if p, err := exec.LookPath(name); err == nil {
                return p, true
            }
        }
        return "", false
    }
    ```
*   **Logic**:
    *   `factory` が `(nil, nil)` を返すと、`codingagent.CreateAll` は黙って飛ばす。CLI が無い環境でも `agentd` は起動する。
    *   `cliPath` の上書き（設定ファイルでの指定）は Part2 の `settings/agentd.yaml` で扱わず、本 Part では PATH 解決のみとする（YAGNI）。

#### 5. [NEW] `shared/libs/go/codingagent/cursor/adapter.go`
*   **Description**: `codingagent.CodingAgent` の実装。プロセスの追跡と `Close` による一括停止を持つ。
*   **Technical Design**:
    ```go
    package cursor

    import (
        "context"
        "os/exec"
        "sync"

        "github.com/axsh/arctic-tern/shared/libs/go/codingagent"
        "github.com/axsh/arctic-tern/shared/libs/go/logger"
    )

    // CursorAdapter is a CodingAgent that runs the Cursor Headless CLI once per turn.
    type CursorAdapter struct {
        cliPath string
        config  *codingagent.AdapterConfig
        logger  logger.Logger

        mu      sync.Mutex
        running map[*exec.Cmd]struct{}
    }

    var _ codingagent.CodingAgent = (*CursorAdapter)(nil)

    // New creates a CursorAdapter that launches cliPath for each turn.
    func New(cfg *codingagent.AdapterConfig, cliPath string) *CursorAdapter

    // Name returns "cursor".
    func (a *CursorAdapter) Name() string

    // CreateSession creates an in-memory session. No process is started until Send.
    func (a *CursorAdapter) CreateSession(ctx context.Context, opts ...codingagent.SessionOption) (codingagent.Session, error)

    // Close kills every running turn process and clears the registry.
    func (a *CursorAdapter) Close() error

    func (a *CursorAdapter) track(cmd *exec.Cmd)
    func (a *CursorAdapter) untrack(cmd *exec.Cmd)
    ```
*   **Logic**:
    *   `New` は `cfg.Logger` が nil のとき `logger.NewDefault(logger.LevelInfo)` を使い、`WithComponent("cursor")` を付ける（`claudecode` と同じ）。
    *   `CreateSession` は `codingagent.NewSessionConfig(opts...)` → `codingagent.ApplyDefaults(cfg, a.config)` の順に適用し、`&cursorSession{adapter: a, cfg: cfg, chatID: cfg.AgentSessionID}` を返す。
    *   `Close` は `running` の各 `cmd.Process.Kill()` を呼び、`running` を空にする。

#### 6. [NEW] `shared/libs/go/codingagent/cursor/session.go`
*   **Description**: `codingagent.Session` の実装。1 ターンごとに CLI を起動し、Cursor の chat ID を保持して次のターンで `--resume` に渡す。
*   **Technical Design**:
    ```go
    package cursor

    import (
        "context"
        "errors"
        "sync"

        "github.com/axsh/arctic-tern/shared/libs/go/codingagent"
    )

    // ErrTurnInProgress is returned when Send is called while a turn is still streaming.
    var ErrTurnInProgress = errors.New("cursor: a turn is already in progress")

    type cursorSession struct {
        adapter *CursorAdapter
        cfg     *codingagent.SessionConfig

        mu      sync.Mutex
        chatID  string // Cursor chat ID; empty until the first turn reports it
        busy    bool
    }

    // Send starts one turn. The returned channel is closed when the turn ends.
    func (s *cursorSession) Send(ctx context.Context, message string) (<-chan codingagent.StreamEvent, error)

    // ID returns the Cursor chat ID (or cfg.AgentSessionID before the first turn reports one).
    func (s *cursorSession) ID() string

    // Close marks the session closed. A running turn is killed by the adapter's tracking.
    func (s *cursorSession) Close() error
    ```
*   **Logic**:
    *   `Send`: `busy` が true なら `ErrTurnInProgress`。`busy = true` にし、`args := buildArgs(s.cfg, s.chatID, message)` を作り、`runTurn(ctx, s.adapter, s.cfg, args, s.onChatID)` を返す。`runTurn` のチャネルが閉じたら `busy = false`（`runTurn` が閉じる直前に `onDone` コールバックを呼ぶ）。
    *   `onChatID(id)`: `chatID` が空のときだけ保存する（resume 中に別 ID で上書きされない）。
    *   `ID()`: `chatID` を返す。空なら空文字のまま返す（arctic-tern 側が最初のターン後に再取得する想定。Step 5 で確認）。

#### 7. [NEW] `shared/libs/go/codingagent/cursor/args.go`
*   **Description**: 1 ターンの argv を組み立てる純粋関数。
*   **Technical Design**:
    ```go
    package cursor

    import "github.com/axsh/arctic-tern/shared/libs/go/codingagent"

    // buildArgs returns argv (without the program name) for one non-interactive turn.
    // resumeID is empty for the first turn of a session.
    func buildArgs(cfg *codingagent.SessionConfig, resumeID, message string) []string {
        args := []string{
            "-p",
            "--output-format", "stream-json",
            "--stream-partial-output",
            "--workspace", cfg.WorkDir,
        }
        if cfg.Model != "" {
            args = append(args, "--model", cfg.Model)
        }
        if resumeID != "" {
            args = append(args, "--resume", resumeID)
        }
        switch codingagent.EffectiveSandboxMode(cfg.SandboxMode) {
        case codingagent.SandboxModeWorkspaceWrite:
            // CLI default permissions (User Review 2, decided after Step 0)
        case codingagent.SandboxModeDangerFullAccess:
            args = append(args, "--force")
        default: // read-only, and any unknown mode: refuse edits
            args = append(args, "--mode", "ask")
        }
        // "--" ends option parsing so a message starting with "-" is not read as a flag.
        return append(args, "--", message)
    }
    ```
*   **Logic**:
    *   `cfg.WorkDir` は空を許さない。空なら `runTurn` の前にエラーを返す（`cursor: work dir is required`）。
    *   `--trust` の要否は Step 0 の採取で確かめ、必要なら `--workspace` の直後に追加する。
    *   `--` の挙動も Step 0 で確かめる。

#### 8. [NEW] `shared/libs/go/codingagent/cursor/protocol.go`
*   **Description**: stream-json の 1 行を `codingagent.StreamEvent` に変換する。
*   **Technical Design**:
    ```go
    package cursor

    import "github.com/axsh/arctic-tern/shared/libs/go/codingagent"

    // streamLine is the common envelope of one stream-json line.
    // Fields beyond type/subtype/session_id are added in Step 5 from the captured fixtures.
    type streamLine struct {
        Type      string `json:"type"`
        Subtype   string `json:"subtype,omitempty"`
        SessionID string `json:"session_id,omitempty"`
    }

    // parseLine converts one stream-json line into zero or more StreamEvents.
    // chatID is non-empty when the line reports the Cursor chat ID.
    // An unknown line type is not an error: it returns no events and is logged by the caller at Debug.
    func parseLine(line []byte) (events []codingagent.StreamEvent, chatID string, err error)
    ```
*   **Logic（マッピングの方針。Step 5 で採取結果に合わせて確定する）**:
    | stream-json | StreamEvent | 備考 |
    | --- | --- | --- |
    | `type=system`, `subtype=init` | `EventSystem`（`SessionID` を設定）、`chatID` を返す | chat ID の取得元 |
    | assistant の文字列（部分出力を含む） | `EventText`（`Content`） | `--stream-partial-output` の断片をそのまま流す |
    | ツール呼び出し開始 | `EventToolUse`（`ToolName`、`ToolInput`、`ToolCallID`） | |
    | ツール結果 | `EventToolResult`（`ToolCallID`、`Content`） | 長さは `MaxToolResultBytes` で切る（Step 6 で実装） |
    | `type=result` | `EventResult`（`Usage` を設定） | 成功時 |
    | `type=result` で失敗 / 非 0 終了 | `EventError`（`Error`） | |
    *   `parseLine` は JSON として壊れた行で `err` を返す。呼び出し側（`runTurn`）は `EventError` を流し、ターンは続ける。

#### 9. [NEW] `shared/libs/go/codingagent/cursor/process.go`
*   **Description**: 1 ターンのプロセス起動、stdout の行読み、イベント送出、終了処理。
*   **Technical Design**:
    ```go
    package cursor

    import (
        "bufio"
        "bytes"
        "context"
        "os"
        "os/exec"
        "time"

        "github.com/axsh/arctic-tern/shared/libs/go/codingagent"
    )

    const (
        defaultScannerBytes = 1 << 20 // 1 MiB per JSONL line when cfg.ScannerMaxTokenBytes is 0
        stderrTailBytes     = 4 << 10 // stderr excerpt kept for the error event
    )

    // runTurn starts one CLI process and streams its events.
    // onChatID is called once with the chat ID when the stream reports it.
    // onDone is called after the process exits and before the channel is closed.
    func runTurn(
        ctx context.Context,
        a *CursorAdapter,
        cfg *codingagent.SessionConfig,
        args []string,
        onChatID func(string),
        onDone func(),
    ) (<-chan codingagent.StreamEvent, error)

    // buildEnv returns os.Environ() plus cfg.EnvVars (cfg wins on conflict).
    func buildEnv(extra map[string]string) []string
    ```
*   **Logic**:
    1. `cfg.WorkDir` が空ならエラー（`cursor: work dir is required`）。
    2. `cfg.MaxExecutionSeconds > 0` なら `context.WithTimeout` で時間を区切る。
    3. `cmd := exec.CommandContext(ctx, a.cliPath, args...)`、`cmd.Dir = cfg.WorkDir`、`cmd.Env = buildEnv(cfg.EnvVars)`。
    4. `stdout` は `StdoutPipe`、`stderr` は `bytes.Buffer` に書き、`stderrTailBytes` を超えたら先頭側を捨てる（末尾を残す）。
    5. `a.track(cmd)` → `cmd.Start()`。失敗ならチャネルを作らず error を返す。
    6. goroutine: `bufio.Scanner` で行を読み、`scanner.Buffer` に `cfg.ScannerMaxTokenBytes`（0 なら `defaultScannerBytes`）を設定。各行を `parseLine` に渡し、`chatID` があれば `onChatID`、イベントは `select { case ch <- ev: case <-ctx.Done(): }` で送る。
    7. 読み終わったら `cmd.Wait()`。非 0 終了なら stderr の末尾を含む `EventError` を送る。`a.untrack(cmd)`、`onDone()`、`close(ch)` の順。
    8. `ctx` が打ち切られた場合は、`EventError`（`context.Cause` 付き）を送ってから閉じる。
*   **Logic（ログ）**: 起動時は `Debug` で `agent`、`work_dir`、引数の**個数**のみを出す。`message` の本文と stderr の本文は `Trace` に限り、`Info` 以上には出さない（coding-rules の統一ロガー規約と、利用者の入力を残さない方針）。

#### 10. [NEW] `shared/libs/go/codingagent/cursor/testdata/stream/`
*   **Description**: Step 0 で採取した stream-json の実出力。ファイル名は採取したシナリオに合わせる（例: `text_only.jsonl`、`tool_use.jsonl`、`error.jsonl`）。
*   **Logic**: 採取時にメールアドレス・トークン・絶対パスのうち利用者固有のものは置換してから保存する。置換した箇所はファイル先頭のコメント行ではなく、別の `README.md` に記録する。

### 検証用 integration の基盤

#### 11. [MODIFY] [scripts/process/build.sh](../../../../../../scripts/process/build.sh)
*   **Description**: ルートモジュールのテストとコンパイルを追加し、feature のバイナリ出力を単一パッケージ前提（`go build -o bin/<name> .`）に直す。
*   **Technical Design**（既存の `build_go` を次の順序に分ける。関数名は既存のものを使う）:
    ```bash
    build_go() {
        step "Go: Root Module"           # 1. ルートの go test ./... (tests/ を除く) と go build ./...
        step "Go: Features"              # 2. features/*/go.mod ごとに go test と go build -o bin/<name> .
    }
    ```
*   **Logic**:
    *   ルート: `cd "$PROJECT_ROOT"`、`go list ./...` から `/tests/` を除いて `go test -v -count=1`。続けて `go build ./...`（出力なし）。失敗時は `FAILED=true` で `return 1`。
    *   feature: 既存の `go build -o "$PROJECT_ROOT/bin/$feature_name" ./...` を `go build -o "$PROJECT_ROOT/bin/$feature_name" .` に変える。
    *   `--help` の文言を更新する。`--backend-only` は既存のオプションを残す（フロントエンドは Part3 で追加）。
    *   `set -euo pipefail` の下で `grep` の空結果が失敗にならないよう、既存と同じく `|| true` を付ける。

#### 12. [MODIFY] [scripts/process/integration_test.sh](../../../../../../scripts/process/integration_test.sh)
*   **Description**: `--categories <csv>` を追加する。カテゴリ `repo` は `./integration/repo/...` に対応する。
*   **Technical Design**:
    ```bash
    # Parsing (added to the existing while-loop)
    --categories)
        if [[ -z "${2:-}" ]]; then fail "--categories requires a value"; exit 1; fi
        CATEGORIES="$2"; shift 2 ;;
    ```
    実行時は `CATEGORIES` を `,` で分け、`./integration/<cat>/...` を並べて `go test -v -count=1 -run "$SPECIFY" <packages>` を呼ぶ。`--categories` が無いときは `./...`（従来どおり）。
*   **Logic**: `--help` に `--categories` を書く。`tests/go.mod` が無ければ従来どおり警告して終了する。

### 統合テスト（repo カテゴリ）

#### 13. [NEW] `tests/integration/repo/module_layout_test.go`
*   **Description**: モジュール構成と依存方向を静的に確かめる。
*   **Technical Design**:
    ```go
    package repo

    // TestRepoModuleLayout checks the module path declared in each go.mod.
    // Expected: root, tests, and every features/*/go.mod that exists.
    func TestRepoModuleLayout(t *testing.T)

    // TestRepoDependencyDirection parses imports of every .go file under shared/libs/go and features/.
    // Rules: shared/... must not import features/...; features/<a> must not import features/<b>.
    func TestRepoDependencyDirection(t *testing.T)
    ```
*   **Logic**:
    *   リポジトリ直下は `filepath.Abs("../../..")`（`tests/integration/repo` から 3 階層上）。
    *   `go.mod` の読み取りは `golang.org/x/mod/modfile` を使わず、`module ` 行の文字列で確かめる（依存を増やさない）。
    *   import の確認は `go/parser.ParseFile(..., parser.ImportsOnly)` で行う。`_test.go` も対象にする。
    *   違反は `t.Errorf` で全件出す（最初の 1 件で止めない）。違反が 0 件であることを `t.Fatalf` で前提として確かめる必要はない（対象ファイルが 1 つも無ければ失敗させる。Part1 で `shared/libs/go/codingagent/cursor` が存在するため）。

## Step-by-Step Implementation Guide

各ステップは「テストを先に書き、失敗を確かめてから実装する」（TDD）。ステップ 0 はゲートであり、通るまで以降に進まない。

0. **【ゲート】stream-json の実出力を採取する**（User Review 1 の承認後）:
   - `agent --help` の `--trust` と `--`、`--workspace` の挙動を確かめる。
   - 一時ディレクトリを作業ディレクトリにして `agent -p --output-format stream-json --stream-partial-output --workspace <tmpdir> -- "<短い質問>"` を実行し、出力を `shared/libs/go/codingagent/cursor/testdata/stream/text_only.jsonl` に保存する。
   - ツールを使う依頼（例: 一時ディレクトリにファイルを作る）でもう 1 回採取し、`tool_use.jsonl` に保存する。
   - 採取した `session_id`（chat ID）が `system/init` のどの項目に入るかを記録する。
   - 採取できなければ停止し、利用者に報告する（推測でマッピングを書かない）。

1. **`.gitignore` と追跡の整理**:
   - `.gitignore` に Proposed Changes 3 の内容を追記する。
   - `git rm -r --cached tmp/` を実行する（User Review 4 (a)）。
   - `git status` で `tmp/` が未追跡・無視になっていることを確かめる。

2. **ルート `go.mod` の作成**:
   - `go.mod` を Proposed Changes 1 のとおり作る。
   - `go get github.com/axsh/arctic-tern@<承認された commit>` を実行し、`require` 行を確定させる。
   - `go mod tidy` で `go.sum` を作る。ツールチェーンの取得に失敗したら停止して報告する。

3. **`tests/go.mod` の作成**: Proposed Changes 2 のとおり作る。

4. **【Red】repo 統合テストを書く**:
   - `tests/integration/repo/module_layout_test.go` を書く（Proposed Changes 13）。
   - `./scripts/process/integration_test.sh --categories repo` は、まだ `--categories` が無いので **Step 9 の後に** 実行する。ここでは `go` を直接呼ばず、Step 9 で `--categories` を入れてから流す。
   - 期待する失敗: `shared/libs/go/codingagent/cursor` がまだ無いため「対象が無い」で落ちること。

5. **【Red】cursor の単体テストを書く**（`shared/libs/go/codingagent/cursor/`）:
   - `args_test.go`: `buildArgs` のテーブル駆動テスト。ケースは次のとおり。
     | ケース | cfg | 期待する argv の要点 |
     | --- | --- | --- |
     | 既定（SandboxMode 空） | WorkDir=`/w` | `--sandbox enabled`、末尾 `-- msg`、`--resume` 無し |
     | danger-full-access | SandboxMode=`danger-full-access` | `--sandbox disabled --force` |
     | resume | resumeID=`chat-1` | `--resume chat-1` |
     | model | Model=`gpt-5` | `--model gpt-5` |
     | 先頭がハイフンのメッセージ | message=`-rf /` | 末尾が `-- -rf /` |
   - `protocol_test.go`: `testdata/stream/*.jsonl` を 1 行ずつ `parseLine` に通し、イベント種別の列（例: `[system, text, text, result]`）を期待値と比べる。期待値は Step 0 の採取結果から書く。壊れた行（`{`）は `err != nil` を確かめる。
   - `init_test.go`: `TestRegister_CLIAbsentIsSkipped` と `TestRegister_CLIPresentCreatesAgent`。前者は `t.Setenv("PATH", t.TempDir())` のうえで `codingagent.CreateAll(&codingagent.AdapterConfig{})` の結果に `cursor` が含まれないことを確かめる。後者は一時ディレクトリに空の実行ファイル `agent` を置き、`PATH` をそこだけにして `Name() == "cursor"` を確かめる。
     *   注意: `CreateAll` は登録済みの全 factory を呼ぶ。この package のテストでは `cursor` 以外は登録されていない（`claudecode` 等を import しない）。
   - `session_test.go`:
     *   `TestSession_SendStreamsEvents`: 一時ディレクトリに fake CLI（シェルスクリプト `cat <fixture>`）を置き、`New(cfg, fakePath)` で `Send` の結果を読む。期待するイベント種別の列と、最後が `EventResult` であることを確かめる。
     *   `TestSession_SecondTurnResumes`: fake CLI が受け取った引数を一時ファイルに書く。1 回目の `Send` で `chatID` が保存され、2 回目の引数に `--resume <chatID>` が入ることを確かめる（状態の遷移の確認）。
     *   `TestSession_ConcurrentSendRejected`: 1 回目のターン（`sleep 5`）の途中で 2 回目の `Send` が `ErrTurnInProgress` になることを確かめる。
     *   `TestAdapter_CloseKillsRunningTurn`: `sleep 30` の fake CLI で `Send` → `Close` の後、3 秒以内にチャネルが閉じ、`EventError` が来ることを確かめる（Testing rules §7 ケース C）。
     *   `TestSession_WorkDirRequired`: `WorkDir` 空で `Send` がエラーを返す。

6. **【Green】cursor を実装する**: Proposed Changes 4〜10 の順（`init.go` → `adapter.go` → `args.go` → `protocol.go` → `process.go` → `session.go`）で実装し、Step 5 のテストを通す。`args.go` と `protocol.go` は純粋関数なので先に通す。

7. **【Refactor】**: `buildEnv` の重複、`stderr` の切り詰めを整える。すべてのテストが通ったまま次へ進む。

8. **`build.sh` の拡張**: Proposed Changes 11 を実装する。`./scripts/process/build.sh` を流し、ルートと feature のテストが通ることを確かめる。

9. **`integration_test.sh` の拡張**: Proposed Changes 12 を実装し、`./scripts/process/integration_test.sh --categories repo` で Step 4 の `TestRepo*` が通ることを確かめる。

10. **コミット単位**（`git add` → `git commit`）:
    1. `chore: ignore bin and tmp outputs and untrack tmp/dist`（Step 1）
    2. `chore: add root and tests go modules`（Step 2・3）
    3. `test: add repo module layout and dependency direction tests`（Step 4）
    4. `test: add cursor adapter unit tests`（Step 5）
    5. `feat: implement cursor headless adapter`（Step 6・7）
    6. `chore: extend build and integration test scripts`（Step 8・9）
    7. Step 0 の採取ファイルは、採取したコミットに含める（`docs:` ではなく `test: add captured stream-json fixtures`）。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**（Part1 完了時）:
   ```bash
   ./scripts/process/build.sh
   ```
   - 期待: ルートモジュールの単体テスト（`shared/libs/go/codingagent/cursor` を含む）がすべて通る。`features/` にはまだ feature が無いので、feature のビルドは「対象なし」の警告で終わる。

2. **Integration Tests（repo カテゴリ）**:
   ```bash
   ./scripts/process/integration_test.sh --categories repo
   ```
   - `Log Verification`: `TestRepoModuleLayout` と `TestRepoDependencyDirection` が PASS し、違反ログが 0 件であること。

3. **Integration Tests（cursor の統合動作）**: Part1 では cursor の統合テストは追加しない。統合動作（`agentd` からの呼び出し）は Part2 の `TestAgentdWorkspace*` で確かめる。単体テストの `TestSession_*` と `TestAdapter_CloseKillsRunningTurn` が、同じ CLI 起動経路（`runTurn`）を通ることで代替する。
   - 理由: 実 CLI を使う統合テストは、ログインと API 呼び出しを伴い、自動化に載せられない（User Review 1）。

4. **E2E**: 対象外（Part1 は GUI を含まない）。

5. **総合判定**: Part1 の完了後に testing-rules §9 の判定を `walkthrough` に書く。特に「fake CLI のテストが実 CLI の出力と一致しているか」（チェック 4 迂回・誤適用）を、Step 0 の採取ファイルとの一致で確かめる。

## Documentation

*   **更新内容**: `shared/libs/README.md` に `codingagent/cursor` を 1 行で追記する（既存の README は `go/` の配置だけを書いているため）。
*   **更新内容**: 仕様書 [000-ModuleAndDirectoryArchitecture.md](../ideas/000-ModuleAndDirectoryArchitecture.md) の 2.3（制約事項）に、本計画で確定した `.gitignore` と `tmp/` の扱い、テスト配置（`tests/integration/<category>/`）、共有ライブラリの先送りを追記する。仕様の内容は変えず、差分の理由だけを書く。

### 総合判定結果（Part1）

**判定**: ⚠️ 条件付き確認完了

#### テスト結果サマリ
- `./scripts/process/build.sh`: PASS（root の単体テスト、`cursor` の全テスト、web のビルド）
- `./scripts/process/integration_test.sh --categories repo`: PASS（`TestRepoModuleLayout`、`TestRepoDependencyDirection`）
- 違反検出の確認: `shared/` から `features/` を import する一時ファイルで `TestRepoDependencyDirection` が落ちることを確かめ、ファイルは削除済み
- `go test -count=3 -race` の `cursor`: PASS（並行の試験を含む）
- 実 CLI の 1 ターン（一時プローブ、削除済み）: `system`・`text`（`PONG`）・`result`（usage 付き）を受信し、chat ID を取得

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
| --- | --- | --- | --- |
| 1 | スキップされたテスト | ✅ | `t.Skip` は使っていない |
| 2 | 部分的なエラー | ✅ | build.sh・integration の出力に WARN・ERROR なし |
| 3 | 迂回処理による偽成功 | ⚠️ | 単体の `TestSession_*` は fake CLI（`cat` と `sleep`）を使う。実 CLI は Step 0 の採取と上の 1 ターンの確認のみで、自動化していない（User Review 1 のとおり） |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | `TestBuildArgs` が sandbox 別の argv を確かめ、実 CLI の確認でも `--mode ask` 経由で編集を拒否する（`ask_refusal.jsonl`） |
| 5 | テスト間の依存・順序 | ✅ | `-count=3` で安定 |
| 6 | カバレッジ | ⚠️ | `parseLine` の error 結果は合成行で確かめた（採取していない）。`--force` の danger-full-access は argv の試験のみで、実行の確認はしていない |
| 7 | 外部システムの状態 | ✅ | `agent` は Cursor にログイン済み。API 呼び出しは Step 0 と上のプローブの 2 回 |

#### 判定理由
全試験が通り、実 CLI の出力を fixture にして写像を確かめた。ただし、実 CLI を自動試験に載せていないこと（チェック 3）と、error 行・danger-full-access の実行を実 CLI で確かめていないこと（チェック 6）を条件として残す。これらは自動試験にはまだ載っていない。実 CLI を使う試験は、ログインと API 呼び出しを伴うため、利用者の承認を得たうえで別途扱う。

## 継続計画について

本計画は 3 つの Part で構成する。Part1（本書）の完了後に Part2、Part3 の順に進む。Part2 は `shared/libs/go/codingagent/cursor` の公開 API（`New`、`CursorAdapter`）に依存する。
