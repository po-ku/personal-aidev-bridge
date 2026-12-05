# 002-WorkspaceRegistry

> **Source Specification**: [002-WorkspaceRegistry.md](../ideas/002-WorkspaceRegistry.md)

## Goal Description

`features/web` に登録済みワークスペース（`name` + 絶対パス `path`）の YAML 永続化ストアと認証保護付き管理 API（`GET`/`POST`/`DELETE /api/web/workspaces`）を追加し、Web UI から一覧選択・新規登録・登録解除でワークスペースを切り替えられるようにする。あわせて `App.tsx` のログイン切替時に出ていた React の controlled/uncontrolled 警告を解消する。

## User Review Required

None.（E2E テスト基盤については `000-ModuleAndDirectoryArchitecture-Part3` および `001-WebChatAndStreaming` と同じく Playwright / Docker は導入せず、Vitest + Go 実バイナリ統合テスト `tests/integration/web/web_workspaces_test.go` で検証する。）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-R1: ワークスペース設定の YAML 永続化・ファイル未存在時の空起動 | Proposed Changes > `features/web/internal/workspaces/store.go`、`features/web/internal/config/config.go`、`settings/web.yaml` |
| REQ-R2: `GET`/`POST`/`DELETE /api/web/workspaces` の認証保護付き API | Proposed Changes > `features/web/internal/workspaces/handler.go`、`features/web/main.go`、`tests/integration/web/web_workspaces_test.go` |
| REQ-R3: パス検証（絶対パス正規化）・不正名 400・重複 409 | Proposed Changes > `features/web/internal/workspaces/store.go`、`handler.go`、`handler_test.go` |
| REQ-R4: Web UI での一覧表示・選択切替・登録・解除 | Proposed Changes > `features/web/web/src/api/workspaces.ts`、`App.tsx`、`App.test.tsx` |
| REQ-RO1: 最後に選択したワークスペースの `localStorage` 記憶 | 先送り（まずサーバー側永続化と一覧切替を確実に動作させる） |
| REQ-RO2: ディレクトリ存在確認オプション | 先送り（テスト・運用時の柔軟性を優先し、本計画では絶対パス形式の検証に留める） |
| 付帯修正: `App.tsx` の controlled/uncontrolled 警告解消 | Proposed Changes > `features/web/web/src/App.tsx`（ログインフォームの `<input>` に `key` を分離） |

## Proposed Changes

依存関係順・テスト先行（TDD）で記述する。

### 1. Backend Config (`features/web/internal/config/`)

#### [MODIFY] `features/web/internal/config/config_test.go`
*   **Description**: `workspaces_path` 省略時の既定値（`"settings/workspaces.yaml"`）と明示指定時の読み込みを検証するテストを追加する。

#### [MODIFY] `features/web/internal/config/config.go`
*   **Description**: `Config` に `WorkspacesPath string \`yaml:"workspaces_path"\`` を追加し、空の場合は `"settings/workspaces.yaml"` を既定値として補完する。

#### [MODIFY] `settings/web.yaml`
*   **Description**: `workspaces_path: "settings/workspaces.yaml"` を追加する。

---

### 2. Backend Workspace Store & Handler (`features/web/internal/workspaces/`)

#### [NEW] `features/web/internal/workspaces/store_test.go`
*   **Description**: YAML ストアの単体テスト。
*   **Technical Design**:
    *   `TestStore_EmptyWhenFileMissing`: ファイル未存在で `List()` が空スライスを返すこと。
    *   `TestStore_AddListRemovePersistsAcrossReload`: `Add` 後に別インスタンスで `NewStore(path)` を作り直しても項目が残ること、`Remove` で消えること。
    *   `TestStore_ValidationAndDuplicates`: 空名・`/` を含む名・相対パスで `ErrInvalidWorkspace`、名前重複・パス重複（`filepath.Clean` 後の一致含む）で `ErrDuplicateWorkspace`、存在しない名前の削除で `ErrNotFound` を返すこと。

#### [NEW] `features/web/internal/workspaces/store.go`
*   **Description**: `sync.Mutex` で保護された YAML ファイル永続化ストア。原子的書き込み（同一ディレクトリに一時ファイル作成 → `os.Rename`）を行う。
*   **Technical Design**:
    ```go
    package workspaces

    var (
        ErrInvalidWorkspace   = errors.New("invalid workspace")
        ErrDuplicateWorkspace = errors.New("workspace already exists")
        ErrNotFound           = errors.New("workspace not found")
    )

    type Workspace struct {
        Name string `yaml:"name" json:"name"`
        Path string `yaml:"path" json:"path"`
    }

    type Store struct {
        mu   sync.Mutex
        path string
    }

    func NewStore(path string) *Store
    func (s *Store) List() ([]Workspace, error)
    func (s *Store) Add(w Workspace) (Workspace, error)
    func (s *Store) Remove(name string) error
    ```
*   **Logic**:
    *   `Add`: `name := strings.TrimSpace(w.Name)` が空または `/` を含む場合、または `path := filepath.Clean(strings.TrimSpace(w.Path))` が `!filepath.IsAbs(path)` の場合は `ErrInvalidWorkspace`。既存と `Name` または `Path` が一致すれば `ErrDuplicateWorkspace`。
    *   保存時は親ディレクトリを `os.MkdirAll` で確保し、`os.CreateTemp(dir, ".workspaces-*.yaml")` に書いて `os.Rename` する。
    *   `Remove`: 名前一致の要素を除いて保存する。ディスク上のワークスペースディレクトリには一切触れない。

#### [NEW] `features/web/internal/workspaces/handler_test.go`
*   **Description**: HTTP ハンドラの単体テスト。
*   **Technical Design**:
    *   `GET /api/web/workspaces` → 200 JSON 配列
    *   `POST /api/web/workspaces` → 201 Created、相対パスや不正名で 400、重複で 409
    *   `DELETE /api/web/workspaces/{name}` → 204 No Content、未存在で 404

#### [NEW] `features/web/internal/workspaces/handler.go`
*   **Description**: `/api/web/workspaces` および `/api/web/workspaces/{name}` を処理する HTTP ハンドラ。
*   **Technical Design**:
    ```go
    package workspaces

    func NewHandler(store *Store) http.Handler
    ```

#### [MODIFY] `features/web/main.go`
*   **Description**: `workspaces.NewStore(cfg.WorkspacesPath)` と `workspaces.NewHandler(wsStore)` を生成し、`mux.Handle("/api/web/workspaces", guard.Middleware(wsHandler))` および `mux.Handle("/api/web/workspaces/", guard.Middleware(wsHandler))` を登録する（`auth.Guard.Middleware` 配下で保護し、`/api/v1/` の `agentd` プロキシより優先して処理する）。

---

### 3. Frontend (`features/web/web/src/`)

#### [NEW] `features/web/web/src/api/workspaces.test.ts`
*   **Description**: `listWorkspaces` / `addWorkspace` / `removeWorkspace` の単体テスト（`fetch` モック）。

#### [NEW] `features/web/web/src/api/workspaces.ts`
*   **Description**: `/api/web/workspaces` API クライアント。
*   **Technical Design**:
    ```ts
    export type Workspace = {
      name: string;
      path: string;
    };

    export function listWorkspaces(): Promise<Workspace[]>;
    export function addWorkspace(name: string, path: string): Promise<Workspace>;
    export function removeWorkspace(name: string): Promise<void>;
    ```

#### [MODIFY] `features/web/web/src/App.test.tsx`
*   **Description**: 起動時の登録済みワークスペース一覧取得・ボタンクリックによる切替・新規登録フォーム・登録解除を検証するケースを追加する。

#### [MODIFY] `features/web/web/src/App.tsx`
*   **Description**:
    *   起動時（`useEffect`）に `listWorkspaces()` を呼び出し、登録済みワークスペースを一覧表示する。
    *   各ワークスペースの選択ボタン（`data-testid="ws-select-<name>"`）で既存の `loadWorkspace(ws.path)` を呼び出し、解除ボタン（`aria-label="解除 <name>"`）で `removeWorkspace(ws.name)` を呼ぶ。
    *   登録フォーム（`aria-label="ワークスペース名"`、`aria-label="ワークスペースパス"`、`button`「追加」）を追加する。既存の直接切替フォームも残すか、追加フォームと並置して後方互換を保つ。
    *   ログイン画面の `<input key="login-token" ...>` を分離し、controlled/uncontrolled 警告を解消する。

---

### 4. Integration Tests (`tests/integration/web/`)

#### [NEW] `tests/integration/web/web_workspaces_test.go`
*   **Description**: 実バイナリ `bin/web`（認証 Cookie 付き）に対して以下を貫通検証する。
    1. `TestWebWorkspacesCRUDAndPersistence`: 未認証 401 → ログイン → `POST /api/web/workspaces`（`proj-a`）→ `GET` で取得 → 相対パス 400・重複 409 → `bin/web` を再起動しても `proj-a` が残る → `DELETE /api/web/workspaces/proj-a` → 204 かつディスク上のディレクトリは残存。

---

## Step-by-Step Implementation Guide

1. **Step 1【Red → Green】Config 拡張 (`features/web/internal/config/`)**:
   *   `config_test.go` を更新し、`config.go` と `settings/web.yaml` に `workspaces_path` を追加する。
2. **Step 2【Red → Green】Workspace Store & Handler (`features/web/internal/workspaces/`)**:
   *   `store_test.go` → `store.go`、`handler_test.go` → `handler.go` を TDD で実装し、`features/web/main.go` へ配線する。
   *   `./scripts/process/build.sh --skip-frontend` で Go 単体テスト通過を確認する。
3. **Step 3【Red → Green】Frontend API & UI (`features/web/web/src/`)**:
   *   `workspaces.test.ts` → `workspaces.ts`、`App.test.tsx` → `App.tsx` を実装する。
   *   `./scripts/process/build.sh` で全単体テスト・Vite ビルド・`bin/web` ビルドの通過を確認する。
4. **Step 4【Red → Green】統合テスト (`tests/integration/web/web_workspaces_test.go`)**:
   *   `web_workspaces_test.go` を作成し、Verification Plan のコマンドを実行して通過を確認する。
5. **Step 5（コミット・遠方知識記録・プッシュ）**:
   *   論理単位でコミットし、Verification Plan の全コマンドと総合判定を実施する。

---

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   期待: `workspaces`（Go）・`workspaces.test.ts`・`App.test.tsx` を含む全単体テストが警告・エラーなく通過し、`bin/agentd`・`bin/web` が生成される。

2. **Integration Tests（`web` ワークスペース管理）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebWorkspaces"
   ```
   *   **Log Verification**: `bin/web` ログに `panic` や認証トークン出力が無いこと。

3. **Regression Tests（全カテゴリ）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo,agentd,web"
   ```

4. **E2E Tests について**:
   *   Playwright / Docker 基盤は未導入のため対象外とし、`tests/integration/web/web_workspaces_test.go` による実バイナリ `bin/web` 再起動込みの貫通テストで代替する。

### テスト項目設計セルフレビュー & 総合判定

*   **網羅性**: REQ-R1〜R4 および検証シナリオ 1〜4 がすべて単体テストまたは統合テストに対応している。
*   **証拠の十分性**: YAML 永続化は `bin/web` 再起動を挟んだ統合テストで、非破壊性は `os.Stat` で直接確認する。
*   **総合判定**: 上記 1〜3 のコマンドがすべて exit 0 で通過し、Log Verification に異常が無いことをもって完了とする。

---

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/feat-core/ideas/002-WorkspaceRegistry.md`
*   **更新内容**: 実装中に API や設定項目に微修正が生じた場合は反映する（変更が無ければ更新不要）。
