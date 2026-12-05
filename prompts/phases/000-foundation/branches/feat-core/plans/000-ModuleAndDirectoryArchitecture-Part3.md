# 000-ModuleAndDirectoryArchitecture Part3: web（SPA とブリッジ）

> **Source Specification**: [000-ModuleAndDirectoryArchitecture.md](../ideas/000-ModuleAndDirectoryArchitecture.md)
>
> **Series**: [Part1](000-ModuleAndDirectoryArchitecture-Part1.md)（基盤・Cursor アダプタ） → [Part2](000-ModuleAndDirectoryArchitecture-Part2.md)（agentd・破棄） → Part3（本書）
> 3 つの Part はすべて作成済み。レビューは 3 つまとめて行う。Part3 は Part2 の公開ポート API（`/api/v1/sessions`、`DELETE /api/v1/sessions/{id}`）に依存する。

## Goal Description

`features/web` を作る。次の 3 つを 1 つの `bin/web` にまとめる。

1. React + TypeScript + Vite の SPA（`features/web/web/`）。ワークスペースの指定、セッション一覧、セッションの破棄を行う。
2. Go の HTTP サーバー。SPA の静的ファイルを `embed` で配り、`/api/` を `agentd` の公開ポートへ転送する（SSE を即時に流す）。
3. ビルド・テストの配線。`build.sh` に frontend 段（`npm ci`、`vitest`、`vite build`）を加え、`--skip-frontend` でも Go がコンパイルできるようにする。

モバイル端末からの接続（bind アドレスと認証）は本 Part の対象外とし、User Review 1 で扱う。

## User Review Required

1. **モバイルからの接続（決定: 簡易認証 + Tailscale 隔離）**:
   - 端末からは Tailscale（tailnet）経由で接続する。ネットワーク的な隔離は Tailscale に任せる。
   - `features/web` は **簡易認証**（共有トークンによるログイン。Proposed Changes 8a）で入口を守る。
   - `settings/web.yaml` の `listen_addr` は既定 `127.0.0.1:8080`。tailnet で届かせるときは、利用者が環境ごとに tailnet 側の address を設定する（コードには書かない）。
   - `features/agentd` の公開ポートは `127.0.0.1` のみ（Part2 の既定）。web だけが agentd に到達する。
2. **proxy 方式への変更**: 仕様 REQ-M2 は「`features/web` は `arctic-tern/client/v1` で `agentd` と通信する」と書いた。本計画は `httputil.ReverseProxy` による透過転送とし、`features/web` は `client/v1` に依存しない。理由: 一覧・破棄・SSE の要素をすべて `agentd` の HTTP API にそのまま流せるため、型を二重に持つ必要が無い（YAGNI）。仕様書の REQ-M2 をこの方式に直すことの承認が必要。**承認済み**（仕様書の REQ-M2 を反映済み）。
3. **対象ワークスペースの指定（REQ-W5 の代用）**: 登録の仕組みは未決（`backlog:5ded9480-a52f-43b7-a0bf-aff566caa175`）のため、Web UI は絶対パスを直接入力する。登録機能を作ったら置き換える。
4. **E2E テストと単体テストの待ち方（testing-rules との対応）**:
   - testing-rules §10 は GUI に E2E（Playwright、Docker の E2E 基盤）を求めている。このリポジトリには E2E 基盤が無い。**決定: `tests/e2e/` のディレクトリだけを用意し（`.gitkeep` のみ追跡）、E2E 基盤は導入しない。**理由: Docker 基盤と Playwright の導入は範囲が大きく、本 Part の目的（ワークスペース切替の動作確認）は vitest（画面の振る舞い）と Go 統合テスト（`bin/web` ＋ `bin/agentd` の実プロセス）で確かめられるため。E2E を入れるかは別の仕様として決める必要がある。
   - §11（SPA 単体試験の遅延ハーネス）は、legalchk の共通準備（`setup.ts`）を前提とした決まりのため、本 Part では導入しない。代わりに、後から読み込む要素は `findBy*` で待つ（testing-rules §11 の基本の部分のみ）。
   E2E 基盤の導入は別の仕様として扱う（決定済み）。
5. **`npm` の依存固定**: `features/web/web/package-lock.json` を追跡する。`npm ci` を使う。Node 24 / npm 9.2 のローカル環境で動くことは Step 0 で確かめる。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-M1 `features/web/go.mod` の仮モジュールパスの是正 | Proposed Changes > 1 `go.mod` |
| REQ-M2 `features/web` の配信・ブリッジ API・SSE リレー | Proposed Changes > 2 `main.go`、> 3 `internal/server/handler.go`（User Review 2） |
| REQ-M2 `features/web` の Web Push 購読・配信 | 先送り（本 Part の範囲外。通知は次の仕様で扱う） |
| REQ-M5 React + TypeScript + Vite の SPA | Proposed Changes > 6〜11 `web/` 配下 |
| REQ-M5 `//go:embed` による単一バイナリ配信 | Proposed Changes > 4 `assets.go` |
| REQ-M5 `dist/` と `node_modules/` を追跡しない | Part1 Proposed Changes 3（`.gitignore`） |
| REQ-M5 `--skip-frontend` でも Go がコンパイルできる | Proposed Changes > 12 `build.sh`（placeholder） |
| REQ-M7 `build.sh` の frontend 段と `--skip-frontend` | Proposed Changes > 12 `build.sh` |
| REQ-W1 切替（UI が現在のワークスペースを保持し、切替で agentd を再起動しない） | Proposed Changes > 9 `App.tsx`、> 13 統合テスト（agentd の PID 不変） |
| REQ-W2 分離（切替時に前のワークスペースの行を残さない） | Proposed Changes > 9 `App.tsx`、> 10 `App.test.tsx` のケース 3 |
| REQ-W3 切替で残る・戻ると見える | Proposed Changes > 10 `App.test.tsx` のケース 1、Part2 の統合テスト |
| REQ-W4 UI から破棄する | Proposed Changes > 9 `App.tsx`、> 10 `App.test.tsx` のケース 2 |
| REQ-W5 登録 | 先送り。Proposed Changes > 9 の入力欄で代用（User Review 3） |
| REQ-S1 簡易認証と Tailscale 隔離（決定） | Proposed Changes > 8a `auth/auth.go`、> 5 `config.go`（`auth_token_env`）、> 2 `main.go`（Guard の配線）、> 9 `App.tsx`（ログイン表示）、> 17 統合テスト（未ログインの拒否） |
| 仕様 検証シナリオ 5.9 agentd の PID 不変 | Proposed Changes > 13（実 `bin/agentd` を起動し、web 経由の切替の前後で PID と生存を確かめる） |
| 仕様 検証シナリオ 4.1 `/` が `index.html` を 200 で返す | Proposed Changes > 13 |
| 仕様 検証シナリオ 4.2 `/api/health` の疎通表示 | 本 Part では `/healthz`（web 自身）と、`/api/v1/health`（agentd 側の既存 API）の転送で代用する。web の表示は持たない |

## Proposed Changes

### Go（`features/web`）

#### 1. [MODIFY] [features/web/go.mod](../../../../../../features/web/go.mod)
*   **Description**: 仮モジュールパス `github.com/axsh/tokotachi/features/web` を是正し、ルートを参照する。
*   **Technical Design**:
    ```go
    module github.com/po-ku/personal-aidev-bridge/features/web

    go 1.27.0

    require (
        github.com/po-ku/personal-aidev-bridge v0.0.0
        gopkg.in/yaml.v3 v3.0.1
    )

    replace github.com/po-ku/personal-aidev-bridge => ../../

    replace github.com/maximhq/bifrost/core => github.com/axsh/bifrost/core v0.0.0-20260907025407-e05e7f8ca72a
    ```
*   **Logic**: 現在の `features/web/go.mod` は `go 1.24.0` と仮パスを持つ。`go 1.27.0` に上げ、`main.go` を置き換える。`arctic-tern` への `require` は不要（proxy 方式のため。User Review 2）。

#### 2. [MODIFY] [features/web/main.go](../../../../../../features/web/main.go)
*   **Description**: 現在の「Hello, World!」を置き換える。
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

        "github.com/po-ku/personal-aidev-bridge/features/web/internal/config"
        "github.com/po-ku/personal-aidev-bridge/features/web/internal/server"
    )

    // main flags: -config (default "settings/web.yaml").
    func main()
    ```
*   **Logic**:
    1. `config.Load(*cfgPath)`。失敗は `log.Fatalf`。
    2. `dist, err := distFS()`（`assets.go`）。`fs.Sub` の失敗は起動失敗。
    3. `agentdURL, _ := url.Parse(cfg.AgentdURL)`（`config.Load` で検証済み）。
    4. `handler := server.NewHandler(agentdURL, dist)`。
    5. `http.Server{Addr: cfg.ListenAddr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}`。`ListenAndServe` を goroutine で動かし、`SIGINT`/`SIGTERM` で `Shutdown(ctx with 5s)`。

#### 3. [NEW] `features/web/internal/server/handler.go`
*   **Description**: 1 つの `http.Handler` で、SPA 配信と `/api/` の転送を行う。
*   **Technical Design**:
    ```go
    package server

    import (
        "io/fs"
        "net/http"
        "net/http/httputil"
        "net/url"
    )

    // NewHandler serves the SPA from static and forwards /api/ to agentd.
    // static must contain index.html at its root when the frontend is built.
    func NewHandler(agentd *url.URL, static fs.FS) http.Handler

    // newProxy returns a reverse proxy to agentd with FlushInterval -1 (immediate SSE flush).
    func newProxy(agentd *url.URL) *httputil.ReverseProxy

    // serveSPA serves an existing file, or index.html for any other GET path (client-side routes).
    func serveSPA(static fs.FS, w http.ResponseWriter, r *http.Request)
    ```
*   **Logic**（`NewHandler` の振り分け順）:
    1. `/healthz`: `200 ok`（web 自身の生存確認。GET のみ）。
    2. `/api/` で始まる: `newProxy(agentd).ServeHTTP`。メソッドは制限しない（DELETE を通す）。
    3. それ以外で `GET` / `HEAD`: `serveSPA`。
    4. それ以外のメソッド: `405`。
    5. `serveSPA` の中で `index.html` が `static` に無ければ `503` と `frontend is not built: run scripts/process/build.sh`。
    6. 既存の通常ファイル（`fs.Stat` が通常ファイル）は `http.FileServerFS(static).ServeHTTP` に渡す。無ければ `index.html` を返す（`Content-Type: text/html; charset=utf-8`）。
*   **Logic（プロキシの Director）**: `req.URL.Scheme` と `Host` を `agentd` に揃える。パスとクエリはそのまま渡す（`/api/v1/sessions?work_dir=...` が agentd の `/api/v1/sessions?work_dir=...` になる）。`Director` の書き換えは `httputil.NewSingleHostReverseProxy` の既定に任せ、`FlushInterval = -1` のみ設定する。

#### 4. [NEW] `features/web/assets.go`
*   **Description**: SPA のビルド成果物を埋め込む（`package main`）。
*   **Technical Design**:
    ```go
    package main

    import (
        "embed"
        "io/fs"
    )

    // distEmbed holds the Vite build output. The "all:" prefix includes dot files,
    // so the placeholder dist/.gitkeep keeps the pattern valid when the frontend is not built.
    //
    //go:embed all:web/dist
    var distEmbed embed.FS

    // distFS returns the embedded files rooted at web/dist.
    func distFS() (fs.FS, error) { return fs.Sub(distEmbed, "web/dist") }
    ```
*   **Logic**: `web/dist/` は `build.sh` が作る。Git には `web/dist/.gitkeep` だけを残す（Part1 の `.gitignore` で、`dist/*` を無視し `.gitkeep` を追跡対象にする）。`.gitkeep` は tracked にしてよい（`.gitignore` の例外に入れてあるため）。

#### 5. [NEW] `features/web/internal/config/config.go`
*   **Description**: `settings/web.yaml` の読み込みと検証。
*   **Technical Design**:
    ```go
    package config

    // Config is the web server configuration.
    type Config struct {
        ListenAddr string `yaml:"listen_addr"` // e.g. "127.0.0.1:8080" (User Review 1)
        AgentdURL  string `yaml:"agentd_url"`  // e.g. "http://127.0.0.1:8787" (agentd public listener)
    }

    // Load reads and validates the YAML file at path.
    func Load(path string) (Config, error)

    // validate checks that ListenAddr is host:port and AgentdURL is an absolute http(s) URL.
    func validate(c Config) error
    ```
*   **Logic**:
    *   `yaml.v3` で読む（`KnownFields(true)` で未知のキーを拒否し、設定ミスを起動時に出す）。
    *   `validate`: `net.SplitHostPort(ListenAddr)` が通ること。`url.Parse(AgentdURL)` の `Scheme` が `http`/`https` で `Host` が空でないこと。違反は具体的な項目名を含むエラーにする。

#### 6. [NEW] `settings/web.yaml`
*   **Description**: 既定の設定。
*   **Technical Design**:
    ```yaml
    # Web server configuration.
    # listen_addr is loopback only by default (see User Review 1).
    listen_addr: "127.0.0.1:8080"
    agentd_url: "http://127.0.0.1:8787"
    ```

#### 7. [NEW] `features/web/internal/server/handler_test.go`
*   **Description**: 配信と転送の単体テスト。`httptest` と `testing/fstest` を使う（外部通信は無い。上流は `httptest` の偽 agentd）。
*   **Technical Design**:
    ```go
    // TestHandler_ProxiesSSEWithoutBuffering: upstream flushes one event then waits for release.
    // The client must read the first event before release is closed.
    func TestHandler_ProxiesSSEWithoutBuffering(t *testing.T)

    // TestHandler_ForwardsAPIPathAndQuery: upstream sees the same path and query.
    func TestHandler_ForwardsAPIPathAndQuery(t *testing.T)

    // TestHandler_ServesIndexForClientRoute: GET /tasks/x returns index.html.
    func TestHandler_ServesIndexForClientRoute(t *testing.T)

    // TestHandler_ServesStaticAsset: GET /assets/app.js returns the file body.
    func TestHandler_ServesStaticAsset(t *testing.T)

    // TestHandler_Returns503WhenNotBuilt: empty fstest.MapFS; GET / returns 503 with the build hint.
    func TestHandler_Returns503WhenNotBuilt(t *testing.T)

    // TestHandler_RejectsPOSTOutsideAPI: POST / returns 405.
    func TestHandler_RejectsPOSTOutsideAPI(t *testing.T)
    ```
*   **Logic**（SSE テストの確かめ方）: 上流は `w.Write([]byte("data: first\n\n")); flusher.Flush()` の後に `<-release` で待つ。クライアントは `bufio.Reader.ReadString('\n')` で 1 行目を読み、読めたら `close(release)`。`ReadString` が `time.After(3 * time.Second)` より先に返ること（case C の上限）を確かめる。

#### 8. [NEW] `features/web/internal/config/config_test.go`
*   **Description**: 設定の読み込みと検証。
*   **Technical Design**: `TestLoad_ValidFile`、`TestLoad_UnknownKeyRejected`（`KnownFields`）、`TestLoad_InvalidAgentdURL`（テーブル: 空、スキーム無し、`ftp://`）、`TestLoad_InvalidListenAddr`（`8080` のみ）。一時ファイルを `t.TempDir()` に書く。

#### 8a. [NEW] `features/web/internal/auth/auth.go`
*   **Description**: 簡易認証。共有トークン（環境変数から読む）でログインし、HMAC の値を Cookie に入れる。`/healthz` と `/login` 以外の全ルートを守る。Tailscale の隔離と組み合わせる前提のため、TLS は終端しない（tailnet 内の WireGuard 暗号化に任せる。User Review 1）。
*   **Technical Design**:
    ```go
    package auth

    import "net/http"

    const cookieName = "pab_session"

    // Guard checks the shared token and the session cookie.
    type Guard struct {
        token      []byte // never logged, never returned
        cookieVal  string // HMAC-SHA256(token, "pab-web-session"), hex
    }

    // NewGuard returns a Guard. It fails when token is shorter than 16 bytes.
    func NewGuard(token string) (*Guard, error)

    // Middleware rejects requests without a valid cookie.
    // API paths (/api/...) get 401; other paths get 303 to /login.
    // /login and /healthz pass through.
    func (g *Guard) Middleware(next http.Handler) http.Handler

    // LoginHandler serves GET /login (form) and POST /login (checks token).
    func (g *Guard) LoginHandler() http.Handler

    // validSession reports whether the request carries the expected cookie (constant-time compare).
    func (g *Guard) validSession(r *http.Request) bool

    // tokenMatches compares two tokens by SHA-256 digest with subtle.ConstantTimeCompare.
    func tokenMatches(given string, want []byte) bool
    ```
*   **Logic**:
    1. `NewGuard`: `len(token) < 16` は error。`cookieVal` は `hmac.New(sha256.New, token)` に `pab-web-session` を書いた hex。
    2. `LoginHandler` の GET: 最小の HTML フォーム（`<form method="post" action="/login">`、`<input type="password" name="token" aria-label="トークン">`）。
    3. `POST`: `r.ParseForm()`。`tokenMatches` が偽なら `401` と「認証に失敗しました」。成功なら `Set-Cookie: pab_session=<cookieVal>; Path=/; HttpOnly; SameSite=Strict; Max-Age=604800`（Secure は付けない。tailnet の HTTP のため。理由は User Review 1）し、`303` で `/` へ。
    4. `Middleware`: `/healthz` と `/login` は素通し。`validSession` が真なら `next`。偽なら `/api/` は `401`、それ以外は `303 /login`。
    5. トークンと Cookie の値は、ログにもエラー文にも出さない。
*   **テスト**: `features/web/internal/auth/auth_test.go`（先に書く）
    | テスト | 確かめること |
    | --- | --- |
    | `TestNewGuard_RejectsShortToken` | 15 バイト以下のトークンで error |
    | `TestMiddleware_APIWithoutCookieIs401` | `/api/v1/sessions` を Cookie 無しで叩くと 401 |
    | `TestMiddleware_PageWithoutCookieRedirectsToLogin` | `/` を Cookie 無しで叩くと 303 `/login` |
    | `TestLogin_WrongTokenRejected` | 誤ったトークンで 401、`Set-Cookie` が無い |
    | `TestLogin_CorrectTokenSetsHardenedCookie` | 正しいトークンで 303、Cookie が `HttpOnly` かつ `SameSite=Strict` |
    | `TestMiddleware_ValidCookieReachesNext` | 発行された Cookie で next に届く |
    | `TestMiddleware_ForgedCookieIs401` | 別の値の Cookie で 401 |
    | `TestMiddleware_HealthzAndLoginAreOpen` | `/healthz` と `GET /login` は Cookie 無しで 200 |
*   **Logic（設定）**: トークンは `settings/web.yaml` の `auth_token_env`（環境変数の名前）で指定し、値はファイルに書かない。環境変数が空なら起動を失敗させる（`main.go`）。

### 認証の配線（`main.go` と設定の追加）

#### 5a. [MODIFY] `features/web/internal/config/config.go` と `settings/web.yaml`
*   `Config` に `AuthTokenEnv string \`yaml:"auth_token_env"\`` を足す。`validate` は空を拒否する。
*   `settings/web.yaml` に `auth_token_env: "PAB_WEB_TOKEN"` を足す。
*   `main.go`: `token := os.Getenv(cfg.AuthTokenEnv)` → `auth.NewGuard(token)` → 失敗は起動失敗。`handler := guard.Middleware(server.NewHandler(agentdURL, dist))`、`/login` は `guard.LoginHandler()` を `http.ServeMux` で結ぶ（`mux.Handle("/login", guard.LoginHandler())`、残りは Middleware 経由）。

### SPA（`features/web/web/`）

#### 9. [NEW] `features/web/web/` 一式
*   **Description**: React + TypeScript + Vite の SPA。
*   **Technical Design**（ファイル一覧）:
    | ファイル | 内容 |
    | --- | --- |
    | `package.json` | scripts: `test`（`vitest run`）、`build`（`tsc --noEmit && vite build`）、`typecheck`。依存: `react`、`react-dom`。開発依存: `vite`、`@vitejs/plugin-react`、`typescript`、`vitest`、`jsdom`、`@testing-library/react`、`@testing-library/jest-dom`、`@types/react`、`@types/react-dom` |
    | `package-lock.json` | `npm install` で生成し追跡する |
    | `tsconfig.json` | `strict: true`、`jsx: react-jsx`、`types: ["vitest/globals", "@testing-library/jest-dom"]` |
    | `vite.config.ts` | `plugins: [react()]`、`build.outDir: "dist"`、`build.emptyOutDir: true`、`test.environment: "jsdom"`、`test.setupFiles: ["./src/test/setup.ts"]` |
    | `index.html` | `<div id="root"></div>` と `<script type="module" src="/src/main.tsx">` |
    | `src/test/setup.ts` | `@testing-library/jest-dom/vitest` を読むだけ（§11 の遅延ハーネスは導入しない。User Review 4） |
    | `src/main.tsx` | `createRoot(document.getElementById("root")!).render(<App />)` |

#### 10. [NEW] `features/web/web/src/api/client.ts`
*   **Description**: `agentd` API への唯一の入口。相対パスだけを使う（`http://localhost` の直書き禁止。coding-rules §5.2）。
*   **Technical Design**:
    ```ts
    // SessionInfo is the subset of arctic-tern client/v1 SessionInfo used by the UI.
    // Field names are confirmed against arctic-tern client/v1/session.go in Step 0.
    export type SessionInfo = {
      id: string;
      agent: string;
      status: string;
      work_dir: string;
      model?: string;
      created_at?: string;
    };

    export class ApiError extends Error {
      constructor(readonly status: number, message: string);
    }

    // apiRequest calls a relative API path and throws ApiError on non-2xx.
    export async function apiRequest<T>(path: string, init?: RequestInit): Promise<T>;

    // listSessions returns sessions that belong to workDir only (agentd filters by work_dir).
    export function listSessions(workDir: string): Promise<SessionInfo[]>;

    // discardSession deletes one session of workDir. Resolves on 204.
    export function discardSession(id: string, workDir: string): Promise<void>;
    ```
*   **Logic**:
    *   `listSessions`: `GET /api/v1/sessions?work_dir=${encodeURIComponent(workDir)}`。
    *   `discardSession`: `DELETE /api/v1/sessions/${encodeURIComponent(id)}?work_dir=${encodeURIComponent(workDir)}`。`204` 以外は `ApiError`。
    *   `apiRequest` は JSON 以外の応答（`text/plain` のエラー本文）を `ApiError.message` に入れる。

#### 11. [NEW] `features/web/web/src/workspace/workspace.ts`
*   **Description**: ワークスペースの絶対パス検証（REQ-W5 の代用の入力の検証）。
*   **Technical Design**:
    ```ts
    // isAbsoluteWorkspace reports whether path looks like an absolute POSIX path.
    export function isAbsoluteWorkspace(path: string): boolean;
    ```
*   **Logic**: `path.startsWith("/")` かつ空白だけではないこと。前後の空白は `trim` してから判定する。

#### 12. [NEW] `features/web/web/src/App.tsx`
*   **Description**: 画面の本体。現在のワークスペースを 1 つ持つ。
*   **Technical Design**:
    ```tsx
    type State =
      | { kind: "idle" }
      | { kind: "loading"; workDir: string }
      | { kind: "ready"; workDir: string; sessions: SessionInfo[] }
      | { kind: "error"; workDir: string; message: string };

    export function App(): JSX.Element;
    ```
*   **Logic**:
    1. ワークスペース入力（`<input aria-label="ワークスペース">`）と「切替」ボタン。入力が `isAbsoluteWorkspace` でなければ、API を呼ばず `error` を出す。
    2. 切替時は、まず `state` を `loading` にして**前のワークスペースの行を消す**（REQ-W2 の UI。混ざって見えない）。その後 `listSessions(workDir)` を呼ぶ。
    3. 応答が返ったら `ready`。古い応答（別のワークスペースへ切り替えた後に届いたもの）は捨てる（`workDir` が現在の入力と一致する時だけ反映する）。
    4. 一覧の各行: `id`、`agent`、`status`、`work_dir`、「破棄」ボタン（`aria-label="破棄 <id>"`）。
    5. 「破棄」: `discardSession(id, workDir)` → 成功後に `listSessions(workDir)` を呼び直す（行を手で消さない）。失敗は `error`。
    6. 表示文言は日本語。コードのコメントは英語。
    7. 「切替」で `agentd` を操作する API は呼ばない。ワークスペースの切替は一覧の再取得だけ（REQ-W1）。
    8. いずれかの API が `ApiError(401)` を返したら `kind: "login"` にし、ログイン画面（`<form method="post" action="/login">`、入力欄 `aria-label="トークン"`）を出す。ログイン送信はブラウザの通常のフォーム送信で行う（`fetch` を使わない。送信後に `303` で `/` に戻る）。

#### 13. [NEW] `features/web/web/src/App.test.tsx`
*   **Description**: 画面の振る舞いの単体テスト（vitest）。`../api/client` を `vi.mock` で差し替える。
*   **Technical Design**（ケース）:
    | # | ケース | 確かめること |
    | --- | --- | --- |
    | 1 | 切替で一覧を取り直す | `listSessions("/ws-b")` が呼ばれ、`ws-b` の行だけが出る（`findByText`） |
    | 2 | 破棄 | `discardSession("S1", "/ws-a")` が呼ばれ、その後 `listSessions("/ws-a")` が呼ばれ、行が消える |
    | 3 | 切替で前の行を残さない | `ws-b` の応答を遅らせる（deferred promise）。切替直後に `ws-a` の行が**無い**こと。その後 `ws-b` の行が出ること |
    | 4 | 古い応答を捨てる | `ws-a` の応答を遅らせ、先に `ws-b` に切り替える。後から届いた `ws-a` の行が表示されないこと |
    | 5 | 相対でないパス | `"ws-a"` を入れると API が呼ばれず、エラーが出ること |
    | 6 | API エラー | `listSessions` が `ApiError(503)` で拒否 → エラー文言が出ること |
    | 7 | 未ログイン | `listSessions` が `ApiError(401)` で拒否 → ログイン画面（トークン入力欄）が出ること |
*   **Logic**: 後から出る要素は `await screen.findByText(...)`、「出ないこと」は `await waitFor(() => expect(...))` と `queryByText(...)` を組み合わせる（§11 の基本）。

#### 14. [NEW] `features/web/web/src/api/client.test.ts`
*   **Description**: `client.ts` の URL 組み立てと `ApiError` の単体テスト。`fetch` を `vi.stubGlobal` で差し替える。
*   **Technical Design**: `listSessions("/ws a")` が `?work_dir=%2Fws%20a` になること、`discardSession` が `DELETE` で、204 で resolve、500 で `ApiError(500)` を投げることを確かめる。

### ビルドとテストの配線

#### 15. [MODIFY] [scripts/process/build.sh](../../../../../../scripts/process/build.sh)
*   **Description**: `build_frontend` を追加し、`--skip-frontend` を実装する。順序は **root → frontend → features**（web の Go ビルドは `dist` の埋め込みに依存する）。
*   **Technical Design**（追加する関数と分岐）:
    ```bash
    SKIP_FRONTEND=false
    # argument parsing: --skip-frontend) SKIP_FRONTEND=true; shift ;;

    build_frontend() {
        step "Frontend: features/web/web"
        local dir="$PROJECT_ROOT/features/web/web"
        mkdir -p "$PROJECT_ROOT/features/web/web/dist"
        if [[ "$SKIP_FRONTEND" == "true" ]]; then
            info "Skipping frontend (--skip-frontend). Placeholder dist/.gitkeep ensured."
            touch "$PROJECT_ROOT/features/web/web/dist/.gitkeep"
            return 0
        fi
        cd "$dir"
        npm ci
        npm run typecheck
        npm test
        npm run build
        touch dist/.gitkeep   # vite empties dist; restore the placeholder
        cd "$PROJECT_ROOT"
    }
    ```
*   **Logic**:
    *   `npm ci` は `package-lock.json` を使う。失敗は `FAILED=true` で `return 1`。
    *   `--skip-frontend` は開発時の高速検証用。最終検証（Verification Plan）は `--skip-frontend` を付けない（planning-rules §3.3）。
    *   `build_go` の feature ループは、`features/web` の `bin/web` を作る（`go build -o bin/web .`）。

### 統合テスト（web カテゴリ・agentd 連携）

#### 16. [NEW] Part2 の helper の移動: `tests/integration/support/procs/procs.go`（Part2 の統合テストのヘルパーを移す）
*   **Description**: Part2 の `startAgentd`、`writeFakeAgent`、`freePorts` を、`tests/integration/agentd` と `tests/integration/web` の両方から使えるよう、`support/procs` パッケージへ移す。
*   **Technical Design**:
    ```go
    package procs

    // Agentd is a running bin/agentd process.
    type Agentd struct { Cmd *exec.Cmd; BaseURL string; Stdout *bytes.Buffer }

    // StartAgentd starts bin/agentd with configPath and extra env, and waits for GET /health (10s).
    func StartAgentd(t *testing.T, binPath, configPath string, env []string) *Agentd

    // Stop sends SIGINT and waits (5s). Returns the exit error, if any.
    func (a *Agentd) Stop() error

    // WriteFakeAgent writes an executable "agent" that exits 0 for any argument.
    func WriteFakeAgent(t *testing.T, dir string) string

    // FreePorts returns n free TCP ports on 127.0.0.1.
    func FreePorts(t *testing.T, n int) []int
    ```
*   **Logic**: Part2 の統合テストを、この helper を使う形に直す（Part2 の Proposed Changes 7 の関数名を `procs.*` に読み替える）。移動は挙動を変えない（同じテストが同じ結果になること）。

#### 17. [NEW] `tests/integration/web/web_binary_test.go`
*   **Description**: `bin/web`（と `bin/agentd`）を実際に起動して、配信・転送・切替の前後の agentd の生存を確かめる。
*   **Technical Design**:
    ```go
    package web

    // TestWebBinaryServesSPAAndProxies: bin/web serves index.html and forwards /api/v1/sessions.
    func TestWebBinaryServesSPAAndProxies(t *testing.T)

    // TestWebBinarySSEPassthrough: an SSE event from agentd reaches the client through bin/web before the stream ends.
    func TestWebBinarySSEPassthrough(t *testing.T)

    // TestWebBinaryRequiresLogin: bin/web started with PAB_WEB_TOKEN set.
    // Without a cookie, /api/v1/sessions returns 401. After POST /login with the token,
    // the returned cookie grants access and the request is proxied.
    func TestWebBinaryRequiresLogin(t *testing.T)

    // TestWebSwitchKeepsAgentdRunning: real bin/agentd; list sessions for two workspaces through bin/web,
    // discard one, and confirm the agentd PID is the same and the process is still alive.
    func TestWebSwitchKeepsAgentdRunning(t *testing.T)
    ```
*   **Logic**:
    1. 前提の確認: `bin/web` と `bin/agentd` が無ければ `t.Fatalf`（build.sh を先に流す）。`features/web/web/dist/index.html` が無ければ `t.Fatalf("frontend not built")`。
    2. `TestWebBinaryServesSPAAndProxies`: 偽 agentd（`httptest` サーバー）を立て、`/api/v1/sessions?work_dir=/ws-a` に固定 JSON を返す。`bin/web` を一時設定（`agentd_url` は偽 agentd、`listen_addr` は `FreePorts`）で起動。`GET /` → 200 かつ本文に `id="root"`。`GET /api/v1/sessions?work_dir=/ws-a` → 偽 agentd の JSON。`GET /healthz` → 200。
    3. `TestWebBinarySSEPassthrough`: 偽 agentd が `data: first\n\n` を flush して待つ。`bin/web` 経由で読み、3 秒以内に `data: first` を受け取る（case C）。
    4. `TestWebSwitchKeepsAgentdRunning`: `procs.StartAgentd`（実 `bin/agentd`、fake agent を PATH に）→ `bin/web` を `agentd_url` に向けて起動。`CreateSession` は agentd へ直接（`client/v1`）で作る（UI の範囲外の準備）。web 経由で `wsA`、`wsB` の一覧を取得し、`wsA` の行を web 経由で `DELETE`。`agentd` の `Cmd.Process.Pid` が起動時と同じで、`Cmd.ProcessState == nil`（まだ生きている）ことを確かめる。
*   **Logic（失敗時）**: `bin/web` の標準エラーの末尾 4 KiB を失敗メッセージに含める。

## Step-by-Step Implementation Guide

前提: Part1、Part2 が完了し、`bin/agentd` が作れる状態。

0. **前提の確認**:
   - `node -v`（24 系）、`npm -v`、`npm ci` が通る環境か確かめる。
   - arctic-tern `client/v1/session.go` の `SessionInfo` の JSON 項目名を読み、`client.ts` の型と一致させる（推測で書かない）。
   - User Review 1〜5 の承認を得る。

1. **Go の骨組み（Red）**: `features/web/go.mod` を Proposed Changes 1 にする。`config_test.go`（Proposed Changes 8）と `handler_test.go`（Proposed Changes 7）を先に書く。`config.go` と `handler.go` が無いので、コンパイルエラーで落ちることを確かめる。

2. **Go の実装（Green）**: `config.go`（Proposed Changes 5）→ `settings/web.yaml`（6）→ `handler.go`（3）→ `auth/auth.go`（8a。テストを先に書く）→ `assets.go`（4）→ `main.go`（2）の順。`features/web/web/dist/.gitkeep` を置いてから `go build` が通ることを確かめる（`--skip-frontend` 相当）。

3. **SPA の骨組み（Red）**: `package.json`、`vite.config.ts`、`tsconfig.json`、`index.html`、`src/test/setup.ts` を作り、`npm install` で lock を作る。`client.test.ts`（14）と `App.test.tsx`（13）を先に書き、`client.ts`、`workspace.ts`、`App.tsx` が無いことで落ちることを確かめる。

4. **SPA の実装（Green）**: `client.ts` → `workspace.ts` → `App.tsx` → `main.tsx`。テストが通ることを `npm test` で確かめる（直接実行は開発時のみ。最終は build.sh）。

5. **build.sh の拡張**（Proposed Changes 15）。`./scripts/process/build.sh --skip-frontend` が通ること（placeholder で Go がコンパイルすること）を確かめる。その後、フラグ無しで通ることを確かめる。

6. **統合テストの helper 移動**（Proposed Changes 16）: Part2 の helper を `support/procs` に移し、Part2 の統合テストが同じく通ることを確かめる。

7. **統合テストを書いて流す**（Proposed Changes 17）:
   ```bash
   ./scripts/process/build.sh
   ./scripts/process/integration_test.sh --categories web --specify "TestWeb"
   ```

8. **コミット単位**:
   1. `chore: replace features/web module path and hello-world main`
   2. `test: add web handler, config, and auth guard tests`
   3. `feat: add web handler with SPA serving and agentd reverse proxy`
   4. `feat: add web config loader and settings`
   5. `chore: add React + TypeScript + Vite SPA scaffold for web`
   6. `test: add workspace switching and discard UI tests`
   7. `feat: implement workspace switching and session discard UI`
   8. `chore: add frontend stage and --skip-frontend to build pipeline`
   9. `refactor: move agentd process helpers to tests/integration/support`
   10. `test: add web binary integration tests`

## Verification Plan

### Automated Verification

1. **Build & Unit Tests（フロントエンドを含む。最終検証）**:
   ```bash
   ./scripts/process/build.sh
   ```
   - 期待: `npm ci`、`typecheck`、`vitest`、`vite build` が通り、`features/web/web/dist/index.html` ができる。`features/agentd` と `features/web` の Go 単体テストが通り、`bin/agentd`、`bin/web` ができる。

2. **Build（開発中の高速検証）**:
   ```bash
   ./scripts/process/build.sh --skip-frontend
   ```
   - 期待: フロントエンドを飛ばしても Go がコンパイルでき、`bin/web` ができる（placeholder の確認）。ただし `bin/web` の `/` は 503 を返す。統合テストの `TestWebBinaryServesSPAAndProxies` は frontend が無いと失敗する（仕様どおり）。

3. **Integration Tests（web カテゴリ）**:
   ```bash
   ./scripts/process/integration_test.sh --categories web --specify "TestWeb"
   ```
   - `Log Verification`: `bin/web` の起動ログに `listening` が出ること。`agentd` のログに `cursor` の登録が出ていること。`500` や `panic` が出ていないこと（testing-rules §9.2）。

4. **回帰（agentd と repo）**:
   ```bash
   ./scripts/process/integration_test.sh --categories agentd,repo
   ```

5. **E2E**: 本 Part では実施しない（User Review 4。`tests/e2e/` は空のディレクトリとして用意する）。GUI の受け入れは vitest（画面の振る舞い）と `TestWebSwitchKeepsAgentdRunning`（実プロセスの経路）で確かめる。E2E を入れる決定がされた場合は、別の計画を作る。

6. **総合判定（testing-rules §9）**: 次の点を `walkthrough` に書く。
   - チェック 3（迂回）: SPA が `listSessions` 以外で `agentd` を叩いていないこと（`client.ts` の呼び出しを grep で確かめる）。
   - チェック 4（誤適用）: `bin/web` が `agent_url` の転送先（偽 agentd / 実 agentd）に届いていること（統合テストのログで確かめる）。
   - チェック 1（スキップ）: 実 CLI（`agent` の本物）は使っていない。fake agent で動かした範囲だけを「確認済み」と書き、実 Cursor CLI での会話は確認していないと明記する。

## Documentation

*   **更新内容**: 仕様書 [000-ModuleAndDirectoryArchitecture.md](../ideas/000-ModuleAndDirectoryArchitecture.md) の REQ-M2 を、proxy 方式（User Review 2 の承認後）に直す。
*   **更新内容**: 仕様書の検証シナリオ 4.2（`/api/health`）を、`/healthz` と `/api/v1/health` の転送に直す。
*   **更新内容**: `features/README.md` の「Adding a Feature」の `devctl scaffold` 記述は、このリポジトリに `devctl` が無いため誤り。直すかどうかは別途確認する（本計画の範囲外）。

## 継続計画について

本 Part が最後の Part。完了後は、次の 3 つの未決を別の仕様として扱う。
- モバイル接続の認証と bind（User Review 1）
- Web Push 通知と Slack 連携（REQ-O1、Web Push）
- 対象ワークスペースの登録（`backlog:5ded9480-a52f-43b7-a0bf-aff566caa175`）
