# 000-ModuleAndDirectoryArchitecture Part2: agentd とワークスペース単位の破棄

> **Source Specification**: [000-ModuleAndDirectoryArchitecture.md](../ideas/000-ModuleAndDirectoryArchitecture.md)
>
> **Series**: [Part1](000-ModuleAndDirectoryArchitecture-Part1.md)（基盤・Cursor アダプタ） → Part2（本書） → [Part3](000-ModuleAndDirectoryArchitecture-Part3.md)（web・SPA）
> 3 つの Part はすべて作成済み。レビューは 3 つまとめて行う。Part2 は Part1 の `cursor.New` と `cursor` 登録に依存する。

## Goal Description

`features/agentd` のバイナリを作る。次を満たす。

1. `arctic-tern/server` を組み込み起動し、`shared/libs/go/codingagent/cursor` をブランクインポートして Cursor アダプタを有効にする。
2. 作業ディレクトリ（ワークスペース）単位のセッション一覧（`work_dir` 指定）は arctic-tern の既存 API をそのまま使う。
3. セッションの破棄（`DELETE /api/v1/sessions/{id}?work_dir=...`）を agentd の前段ハンドラで実装する。破棄はメモリのキャッシュ削除だけでなく、ディスク上の `.tern/<id>/` の削除まで行う。

## User Review Required

1. **破棄 API の置き場所（設計の確認）**: arctic-tern の `AgentService` は `Launch` の中で自分の HTTP サーバーを立て、ハンドラを外から差し替える口を持たない。また、arctic-tern にはセッションを削除する HTTP エンドポイントが無い（`terminate` は状態を変えるだけ）。次の 3 案から選ぶ必要がある。
   | 案 | 内容 | 利点 | 欠点 |
   | --- | --- | --- | --- |
   | **A（本計画の採用案）** | agentd が公開ポートで受け、`DELETE` 以外と `/api/v1/*` を内部ポート（arctic-tern の AgentService、`127.0.0.1:<agent_service.port>`）へ転送する。`DELETE /api/v1/sessions/{id}` だけを agentd 自身が処理する | arctic-tern を変更しない。破棄の処理は agentd の 1 か所に閉じる | 公開ポートが 1 つ増える（ポートの分離は不要という前提とは別に、内部ポートは agentd 内部のみ） |
   | B | arctic-tern 本体に削除 API を追加する（上流の変更） | 最も素直 | 上流リポジトリへの変更と提案が必要。本リポジトリの作業範囲を越える |
   | C | `features/web` がワークスペースのファイルを直接削除する | 実装が最も小さい | web がワークスペースのディスクに触れ、agentd の境界（REQ-W2）を破る。採用しない |
   本計画は **A** で進める。**承認済み。**
2. **破棄の前にターンを止める挙動**: **決定**: 止めてから削除する（`CancelExecution` → `UnregisterActiveSession` → 削除）。利用者は実行中でも切替・破棄をできる。
3. **`settings/agentd.yaml` の vault backend**: **決定**: `vault.backends: [env, keyring]`。arctic-tern の `env` backend（`TERN_VAULT_<PROVIDER>_<KEY>` 環境変数）を先に引き、無ければ `keyring` を使う。headless（CI・サーバー）でも起動でき、テストは環境変数で値を渡せる。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-M2 `features/agentd` は arctic-tern/server を組み込み、Cursor アダプタを公開する | Proposed Changes > 1 `go.mod`、> 2 `main.go` |
| REQ-M4 `agentd` からのブランクインポートで Cursor を有効化 | Proposed Changes > 2 `main.go` |
| REQ-W1 切替（`work_dir` 指定で一覧を取る。agentd は切替状態を持たない） | Proposed Changes > 2（状態を持たない）、> 5 統合テスト（`ListSessions(wsA)` と `ListSessions(wsB)`） |
| REQ-W2 セッションの完全分離（他ワークスペースの ID は 404） | Proposed Changes > 3 `discard/handler.go` の所属チェック、> 4 単体テスト、> 5 統合テスト |
| REQ-W3 切替で残る・再起動後も残る | 保存先 `{workspace}/.tern/{id}/`（arctic-tern 既定）。Proposed Changes > 5 統合テストの再起動ステップ |
| REQ-W4 破棄でディスクの `.tern/<id>/` を削除し、再開できなくする | Proposed Changes > 3 `discard/handler.go` |
| REQ-W4 注記（メモリのキャッシュだけ消えてディスクが残る問題） | Proposed Changes > 3（ディスク削除を明示）、> 4 単体テスト（ディスクの有無を確かめる） |
| 仕様 3.4a 破棄の担当（`agentd` 側か `web` 側か） | 本計画で `agentd` 側に確定（User Review 1 の承認が前提） |
| 仕様 検証シナリオ 5.9 `agentd` の PID が切替で変わらない | 本 Part では agentd は切替に関与しない。PID の確認は、実 `agentd` を使う Part3 の統合テストで行う（Part3 の User Review 4 を参照） |

## Proposed Changes

### 1. [NEW] `features/agentd/go.mod`
*   **Description**: `agentd` の独立モジュール。ルートモジュールを `replace` で参照する。
*   **Technical Design**:
    ```go
    module github.com/po-ku/personal-aidev-bridge/features/agentd

    go 1.27.0

    require (
        github.com/axsh/arctic-tern v0.0.0-00010101000000-000000000000 // pinned in Part1 Step 2; copy that version here
        github.com/po-ku/personal-aidev-bridge v0.0.0
    )

    replace github.com/po-ku/personal-aidev-bridge => ../../

    replace github.com/maximhq/bifrost/core => github.com/axsh/bifrost/core v0.0.0-20260907025407-e05e7f8ca72a
    ```
*   **Logic**:
    *   `arctic-tern` の版は Part1 Step 2 で確定した版と同じものにする（2 つの版が食い違うと `go.sum` が 2 系統になる）。
    *   既存の `features/agentd/go.mod` は無いため新規作成。`go mod tidy` で `go.sum` を作る。

### 2. [NEW] `features/agentd/main.go`
*   **Description**: エントリポイント。arctic-tern の設定ファイルと、公開ポートのフラグを受け取る。
*   **Technical Design**:
    ```go
    package main

    import (
        "context"
        "flag"
        "log"
        "net/http"
        "os/signal"
        "syscall"
        "time"

        "github.com/axsh/arctic-tern/server"
        "github.com/axsh/arctic-tern/shared/libs/go/agentservice"

        _ "github.com/po-ku/personal-aidev-bridge/shared/libs/go/codingagent/cursor" // registers "cursor"

        "github.com/po-ku/personal-aidev-bridge/features/agentd/internal/discard"
        "github.com/po-ku/personal-aidev-bridge/features/agentd/internal/front"
    )

    func main() // flags: -config (arctic-tern config path), -listen (public address, default "127.0.0.1:8787")
    ```
*   **Logic**（起動順）:
    1. `flag` を読む。`-config` の既定は `settings/agentd.yaml`、`-listen` の既定は `127.0.0.1:8787`。
    2. `store := agentservice.NewWorkspaceSessionStore()`。
    3. `srv, err := server.New(server.WithConfigPath(*cfgPath), server.WithSessionStore(store))`。失敗は `log.Fatalf`（`fmt.Print` や標準 `log` の禁止は coding-rules だが、本 Part は `main` の起動失敗だけに標準 `log` を使う。Part1 の `logger` 方針に従い、起動後は arctic-tern の logger を使う）。
    4. `srv.Launch(ctx)`。これで AgentService は `agent_service.port` の `127.0.0.1` に立つ。
    5. `internalURL := "http://127.0.0.1:" + strconv.Itoa(srv.AgentService().Port())`。
    6. `handler := discard.Wrap(front.Proxy(internalURL), srv.AgentService(), store, logger)`。
    7. `httpSrv := &http.Server{Addr: *listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}`。`ListenAndServe` を goroutine で動かす。
    8. `SIGINT`/`SIGTERM` で `httpSrv.Shutdown` → `srv.Shutdown` の順に止める。
*   **Logic（状態）**: `main` は状態を持たない。ワークスペースの選択は要求ごとの `work_dir` だけで決まる（仕様 3.4a）。

### 3. [NEW] `features/agentd/internal/discard/handler.go`
*   **Description**: `DELETE /api/v1/sessions/{id}?work_dir=<abs>` を処理する。それ以外のリクエストは次のハンドラへ渡す。
*   **Technical Design**:
    ```go
    package discard

    import (
        "net/http"

        "github.com/axsh/arctic-tern/shared/libs/go/agentservice"
        "github.com/axsh/arctic-tern/shared/libs/go/codingagent"
        "github.com/axsh/arctic-tern/shared/libs/go/logger"
    )

    // sessionStore is what discard needs from the session store.
    // Defined here (consumer side). *agentservice.WorkspaceSessionStore satisfies it.
    type sessionStore interface {
        codingagent.SessionStore
        agentservice.WorkDirSessionLister
    }

    // execControl is the subset of *agentservice.Server used to stop a running turn.
    type execControl interface {
        CancelExecution(id string) bool
        UnregisterActiveSession(id string)
    }

    // Handler serves DELETE /api/v1/sessions/{id} and delegates everything else.
    type Handler struct {
        next  http.Handler
        ctl   execControl
        store sessionStore
        log   logger.Logger
    }

    // Wrap returns a handler that intercepts session deletion before next.
    func Wrap(next http.Handler, ctl execControl, store sessionStore, log logger.Logger) http.Handler

    func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request)

    // withinDir reports whether child is strictly inside parent (after Clean).
    func withinDir(child, parent string) bool
    ```
*   **Logic**（`ServeHTTP` の順序）:
    1. `r.Method != http.MethodDelete` または path が `/api/v1/sessions/` で始まらない、または path に `/` がさらに含まれる（`/terminate` 等）なら `next.ServeHTTP` に渡す。
    2. `id := strings.TrimPrefix(r.URL.Path, "/api/v1/sessions/")`。空なら 404。
    3. `workDir := r.URL.Query().Get("work_dir")`。空なら `400 work_dir is required`。
    4. `root := filepath.Clean(workDir)`（`filepath.IsAbs(root)` でなければ 400）。
    5. `h.store.ListByStorageRoot(root)` を呼ぶ。これでプロセス再起動後もキャッシュに載る（`WorkspaceSessionStore.Get` の仕様どおり）。エラーなら 500。
    6. `rec, err := h.store.Get(id)`。`err != nil`、または `rec.WorkDir` が `root` と一致しない、または `codingagent.EffectiveStorageRoot(rec)` が `root` と一致しない場合は **404 `session not found`**（他ワークスペースの ID と存在しない ID を区別しない。REQ-W2）。
    7. 実行中なら止める: `h.ctl.CancelExecution(id)` と `h.ctl.UnregisterActiveSession(id)`。
    8. 削除先の確認: `dir := filepath.Clean(rec.SessionDir)` が `agentservice.WayfinderDir(root)` の内側にあること（`withinDir(dir, agentservice.WayfinderDir(root))`）。外なら `500` を返し、何も消さずに Error ログを出す（`record.json` の改ざんに備える）。
    9. `os.RemoveAll(dir)`。失敗は 500。ディスクを消せなければ、メモリのキャッシュも消さない（再試行できるように）。
    10. `h.store.Delete(id)`。失敗は 500。
    11. `204 No Content`。Info ログに `session_id` と `work_dir` のみを出す（本文は出さない）。
*   **Logic（withinDir）**:
    ```go
    func withinDir(child, parent string) bool {
        rel, err := filepath.Rel(parent, child)
        if err != nil || rel == "." || filepath.IsAbs(rel) {
            return false
        }
        return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
    }
    ```

### 4. [NEW] `features/agentd/internal/discard/handler_test.go`
*   **Description**: 破棄の単体テスト。実ディスク（`t.TempDir()`）を使い、外部通信は無い。
*   **Technical Design**:
    ```go
    // fakeStore implements sessionStore on top of a map.
    type fakeStore struct { recs map[string]*codingagent.SessionRecord; deleted []string }

    // fakeCtl records CancelExecution calls.
    type fakeCtl struct { cancelled []string }

    func TestDiscardHandler(t *testing.T)  // table-driven over the cases below
    ```
*   **Logic（テーブル）**:
    | ケース | 入力 | 期待 |
    | --- | --- | --- |
    | GET は次のハンドラへ | `GET /api/v1/sessions/S1?work_dir=/ws-a` | next が呼ばれ 200 |
    | 子パスは次へ | `DELETE /api/v1/sessions/S1/terminate` | next が呼ばれる |
    | work_dir 無し | `DELETE /api/v1/sessions/S1` | 400 |
    | 相対パス | `...?work_dir=ws-a` | 400 |
    | 存在しない ID | `S9` | 404、ディスク不変 |
    | 他ワークスペースの ID | `S1` を `work_dir=/ws-b` で | 404、`ws-a/.tern/S1/` が残る |
    | 正常系 | `S1` を `work_dir=/ws-a` で | 204、`ws-a/.tern/S1/` が無い、`Get` が失敗、`cancelled == ["S1"]` |
    | 改ざんされた SessionDir | `rec.SessionDir` を `t.TempDir()` の外に書き換えた状態 | 500、外側のファイルが残る、レコードが残る |
    | 削除失敗 | `.tern/S1` を読み取り専用にできない環境では省略せず、`RemoveAll` を差し替えられる形（`removeAll` 変数）にして失敗を注入 | 500、レコードが残る |
*   **Logic（テストの前提）**: 正常系のディスク配置は `ws-a/.tern/S1/record.json` と `ws-a/.tern/S1/history/` を作って確かめる（`record.json` の有無まで見る）。

### 5. [NEW] `features/agentd/internal/front/proxy.go`
*   **Description**: arctic-tern の AgentService へ転送するリバースプロキシ。SSE を即時に流す。
*   **Technical Design**:
    ```go
    package front

    import "net/http"

    // Proxy returns a reverse proxy to target (e.g. "http://127.0.0.1:3100").
    // FlushInterval is -1 so server-sent events are flushed as they arrive.
    func Proxy(target string) http.Handler
    ```
*   **Logic**:
    *   `httputil.NewSingleHostReverseProxy(u)`、`FlushInterval = -1`。`u` は `url.Parse` の結果で、失敗は `log.Fatalf`（起動時の設定ミス）。
    *   ヘッダーはそのまま渡す。`X-Forwarded-*` は付けない（同一ホストの内部通信のため）。

### 6. [NEW] `settings/agentd.yaml`
*   **Description**: arctic-tern の設定。`settings/example/config.yaml`（arctic-tern）を写し、ポートだけこのリポジトリ用に変える。
*   **Technical Design**:
    ```yaml
    # agentd configuration (arctic-tern server config).
    # Public API port is set by the -listen flag; agent_service.port is internal only.
    llm_gateway:
      port: 14000
      model_profiles_path: "settings/model_profiles.yaml"

    vault:
      backends: [keyring]   # see User Review 3

    agent_service:
      port: 3100            # internal (127.0.0.1); reached through the agentd front

    log:
      level: "info"
      outputs:
        - type: "stdout"
    ```
    *   `settings/model_profiles.yaml` は arctic-tern の `settings/example/model_profiles.yaml` を写す（Step 0 で内容を確かめ、写し元の版を記録する）。
*   **Logic**: 利用者の環境差はこのファイルを直接書き換えず、`-config` で別ファイルを指定する（coding-rules §6）。

### 7. [NEW] `tests/integration/agentd/agentd_workspace_test.go`
*   **Description**: `bin/agentd` を実際に起動し、ワークスペースの分離・破棄・再起動後の継続を確かめる。
*   **Technical Design**:
    ```go
    package agentd

    // TestAgentdWorkspaceIsolationAndDiscard runs bin/agentd with a fake "agent" CLI on PATH.
    func TestAgentdWorkspaceIsolationAndDiscard(t *testing.T)

    // startAgentd starts bin/agentd with a generated config and returns the public base URL.
    // It waits until GET /health returns 200 (bounded by 10s).
    func startAgentd(t *testing.T, binPath, configPath string, env []string) (baseURL string, stop func())

    // writeFakeAgent writes an executable named "agent" that exits 0 for any argument.
    func writeFakeAgent(t *testing.T, dir string) string

    // freePorts returns n free TCP ports on 127.0.0.1.
    func freePorts(t *testing.T, n int) []int
    ```
*   **Logic**:
    1. `binPath := filepath.Abs("../../../bin/agentd")`。存在しなければ `t.Fatalf("bin/agentd not found: run scripts/process/build.sh first")`（skip しない）。
    2. `wsA := t.TempDir()`、`wsB := t.TempDir()`。
    3. 空きポートを 3 つ取り（`freePorts`）、LLM gateway・WebSocket・AgentService・公開 `-listen` の 4 つを割り当てる。`settings/agentd.yaml` を読み、`agent_service.port` と `llm_gateway.port` を差し替えた一時設定を `t.TempDir()` に書く。`model_profiles_path` は絶対パスにする。
    4. `PATH` の先頭に `writeFakeAgent` の dir を足す。
    5. `startAgentd` → `client := v1.New(baseURL, v1.WithNoTimeout())`（arctic-tern の `client/v1`）。
    6. `client.CreateSession(ctx, v1.SessionRequest{Agent: "cursor", WorkDir: wsA})` → `idA`。同様に `wsB` → `idB`。
    7. `ListSessions(ctx, wsA)` が `idA` のみ、`ListSessions(ctx, wsB)` が `idB` のみを含むこと（REQ-W1、W2）。
    8. 他ワークスペースの ID で削除: `DELETE {base}/api/v1/sessions/{idA}?work_dir={wsB}` → 404。かつ `wsA/.tern/{idA}/record.json` が残る。
    9. 正常な削除: `DELETE ...?work_dir={wsA}` → 204。`wsA/.tern/{idA}/` が無いこと。`ListSessions(wsA)` が空。`ListSessions(wsB)` は `idB` を含む（REQ-W4、W3）。
    10. 再起動の継続: `stop()` で agentd を止め、同じ設定で再起動。`ListSessions(wsB)` が `idB` を含むこと（REQ-W3。ディスクから再読み込みされる）。
    11. `stop()`。
*   **Logic（失敗時の情報）**: 起動に失敗したら、agentd の標準出力末尾 4 KiB を `t.Fatalf` のメッセージに含める（原因の切り分けのため）。

## Step-by-Step Implementation Guide

前提: Part1 が完了し、`shared/libs/go/codingagent/cursor` と `tests/go.mod` と `scripts/process/integration_test.sh --categories` がある状態。

0. **前提の確認**:
   - arctic-tern の `settings/example/model_profiles.yaml` を読み、写し元の commit を記録する。
   - `vault` の backend 名（`env` 等）を arctic-tern の vault 実装で確かめる（User Review 3）。テストで使う値が無ければ停止して報告する。
   - User Review 1（破棄の案 A）と 2（実行中の扱い）の承認を得る。

1. **【Red】破棄ハンドラの単体テストを書く**: `handler_test.go` を Proposed Changes 4 のとおり書く。`handler.go` が無いので、コンパイルできず失敗することを確かめる（テストコードの誤りで落ちていないことを、期待する理由で落ちていることで確かめる）。

2. **【Green】`handler.go` を実装する**: Proposed Changes 3。テーブルの各ケースを通す。`removeAll` 変数は `var removeAll = os.RemoveAll` として持ち、テストから差し替える（テスト専用の差し替え点のみ。製品コードの分岐は作らない）。

3. **【Red】統合テストを書く**: `tests/integration/agentd/agentd_workspace_test.go`（Proposed Changes 7）。`bin/agentd` はまだ無いので、Step 5 のビルド後に走らせる。ここでは書いて置くだけ。

4. **`front/proxy.go` を実装する**（Proposed Changes 5）。単体テストは `proxy_test.go` で、`httptest` の上流サーバーが 2 つのイベントを flush し、クライアントが 2 つ目を待つ前に 1 つ目を受け取れることを確かめる（SSE が即時に流れる証拠）。

5. **`main.go`、`go.mod`、`settings/agentd.yaml` を作る**（Proposed Changes 1、2、6）。`go mod tidy` で `go.sum` を作る。

6. **ビルドしてテストを流す**:
   ```bash
   ./scripts/process/build.sh
   ./scripts/process/integration_test.sh --categories agentd --specify "TestAgentdWorkspace"
   ```
   - 期待: `bin/agentd` ができ、統合テストが通る。

7. **コミット単位**:
   1. `test: add discard handler tests for workspace-scoped session deletion`
   2. `feat: add workspace-scoped session discard handler`
   3. `feat: add front reverse proxy for agentd public listener`
   4. `feat: add agentd binary with cursor adapter registration`
   5. `test: add agentd workspace isolation integration test`

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   - 期待: `features/agentd` の単体テスト（`TestDiscardHandler`、`TestProxy*`）が通り、`bin/agentd` が生成される。

2. **Integration Tests（agentd ワークスペース）**:
   ```bash
   ./scripts/process/integration_test.sh --categories agentd --specify "TestAgentdWorkspace"
   ```
   - `Log Verification`: 起動ログに `cursor` のアダプタ登録（`agent service listening` と `cursor` の文字）が出ること。`failed to create coding agent` の警告が `cursor` について出ていないこと（登録の失敗を見落とさない。testing-rules §9.2 の 2）。

3. **回帰（repo カテゴリ）**: 依存の向きが変わっていないことを確かめる。
   ```bash
   ./scripts/process/integration_test.sh --categories repo
   ```

4. **E2E**: 対象外（Part2 は GUI を含まない）。

## Documentation

*   **更新内容**: 仕様書 [000-ModuleAndDirectoryArchitecture.md](../ideas/000-ModuleAndDirectoryArchitecture.md) の 3.4a に、破棄の経路（公開ポート → agentd の前段ハンドラ → ディスク削除）と、arctic-tern に削除 API が無い事実を追記する。User Review 1 で案 A を承認した後に書く。
*   **更新内容**: `settings/` の説明が必要なら `settings/README.md` を作る（本 Part では作らない。既存に無いため、必要になった時点で作る）。

## 継続計画について

Part3（web・SPA）は、本 Part の公開ポート（`-listen`）の API を使う。Part3 の UI は `DELETE /api/v1/sessions/{id}?work_dir=...` を呼ぶ。API の形を変える場合は Part3 も直す。
