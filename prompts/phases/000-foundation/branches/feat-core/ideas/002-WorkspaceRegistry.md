# 002: 対象ワークスペースの登録・一覧管理

> **前提仕様**: [000-ModuleAndDirectoryArchitecture.md](000-ModuleAndDirectoryArchitecture.md)（Part1〜Part3 完了・検証済み）、[001-WebChatAndStreaming.md](001-WebChatAndStreaming.md)（実装・検証済み）
> **関連バックログ**: `backlog:5ded9480-a52f-43b7-a0bf-aff566caa175`（対象プロジェクトの登録方法）

## 1. 背景 (Background)

`000-ModuleAndDirectoryArchitecture` および `001-WebChatAndStreaming` により、`features/agentd` と `features/web`（モバイル Web UI・簡易認証・SSE ストリーミング対話・ワークスペース分離・破棄）が一通り動作する状態になった。

しかし、現在の Web UI は対象ワークスペースを **絶対パスの手入力** で指定する暫定実装になっている（REQ-W5 先送り）。モバイル端末から複数プロジェクトを切り替えて開発作業を行う運用では、毎回絶対パスを入力するのは非現実的であり、また存在しないディレクトリや意図しないパスへの誤操作も防ぎにくい。

本仕様では、`features/web` の設定ファイル（YAML）によるワークスペース一覧の定義と、Web UI からの一覧選択・追加登録・削除（登録解除）を定義する。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-R1: ワークスペース設定の永続化（設定ファイルベース）**
  - `features/web` は登録済みワークスペース一覧（表示名 `name` と絶対パス `path` の組）を YAML ファイル（例: `settings/workspaces.yaml`、パスは `settings/web.yaml` の `workspaces_path` で指定）で管理すること。
  - 設定ファイルが存在しない場合は空一覧として起動できること。

- **REQ-R2: ワークスペース管理 API (`features/web`)**
  - `features/web` の認証保護配下に以下の API を提供すること（`agentd` へは転送せず `features/web` 自身が処理する）。
    - `GET /api/web/workspaces`: 登録済みワークスペース一覧を返す。
    - `POST /api/web/workspaces`: `{ "name": "...", "path": "/abs/path" }` を受け取り、絶対パスかつ重複でないことを検証したうえで登録し、設定ファイルへ永続化する。
    - `DELETE /api/web/workspaces/{name}`: 指定したワークスペースの登録を解除する（ディスク上のプロジェクトディレクトリや `.tern/` は削除しない）。

- **REQ-R3: パス検証とセキュリティ境界**
  - 登録する `path` は絶対パス（`filepath.IsAbs`）かつ `filepath.Clean` 後の正規化パスであること。
  - 同一パスまたは同一 `name` の重複登録は `409 Conflict` で拒否すること。
  - `name` は空文字や `/` を含まないこと（不正な入力は `400 Bad Request`）。

- **REQ-R4: Web UI でのワークスペース選択・登録・解除**
  - Web UI 起動時に `GET /api/web/workspaces` を呼び出し、登録済みワークスペースを一覧（ボタンまたはセレクト）として表示すること。
  - 一覧からワークスペースを選ぶだけで、既存のワークスペース切替処理（進行中 SSE の中断・セッション一覧取得）が実行されること。
  - Web UI から新しいワークスペース（名前＋絶対パス）を登録、および登録解除できること。

### 2.2 任意要件 (Nice to Have)

- **REQ-RO1: 最後に選択したワークスペースの記憶**
  - ブラウザの `localStorage` に最後に選択したワークスペース名を保存し、再読み込み時に自動選択する。
- **REQ-RO2: ディレクトリ存在確認**
  - 登録時に `os.Stat` でディレクトリが存在しない場合は警告または `400` を返すオプション。

### 2.3 制約事項・対象外

- **Git リモートからの自動 clone** は本仕様の対象外とする（既存のローカルディレクトリを対象とする）。
- **ワークスペース登録解除時の `.tern/` 削除** は行わない（セッション破棄は既存の `DELETE /api/v1/sessions/{id}?work_dir=...` の責務とする）。
- **React controlled/uncontrolled 警告の解消**: `App.tsx` のログイン切替時に出ている軽微な警告もあわせて解消する。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart LR
    UI["Mobile Web UI (SPA)"] -->|"/api/web/workspaces"| Web["features/web\n(internal/workspaces)"]
    Web -->|"read/write"| YAML["settings/workspaces.yaml"]
    UI -->|"/api/v1/sessions?work_dir=..."| Web
    Web -->|"ReverseProxy"| Agentd["features/agentd"]
```

1. **Backend (`features/web/internal/workspaces/`)**
   - `Store`: `sync.Mutex` で保護された YAML ファイル読み書き（原子的書き込み: 一時ファイル作成 → `os.Rename`）。
   - `Handler`: `/api/web/workspaces` および `/api/web/workspaces/{name}` を処理し、`auth.Guard.Middleware` 配下で公開する。
   - `features/web/internal/config/config.go`: `WorkspacesPath string \`yaml:"workspaces_path"\`` を追加（既定: `"settings/workspaces.yaml"`）。
2. **Frontend (`features/web/web/src/`)**
   - `api/workspaces.ts`: `listWorkspaces` / `addWorkspace` / `removeWorkspace`。
   - `App.tsx`: 起動時に登録済みワークスペースを取得して選択 UI を表示し、手入力フォームを「ワークスペース追加」フォームへ置き換える。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **ワークスペースの登録と永続化**
   1. 認証済みの Web UI から名前 `proj-a`、パス `/tmp/ws-a` を登録する。
   2. 一覧に `proj-a` が表示され、`bin/web` を再起動しても `GET /api/web/workspaces` に `proj-a` が残っている。
2. **一覧からのワークスペース切替**
   1. `proj-a` と `proj-b` を登録した状態で、`proj-a` を選択すると `/tmp/ws-a` のセッション一覧が表示される。
   2. `proj-b` を選択すると `/tmp/ws-b` のセッション一覧へ切り替わり、`proj-a` の行は残らない。
3. **不正・重複登録の拒否**
   1. 相対パス `ws-a` の登録は `400` で拒否される。
   2. 既に登録済みの `proj-a` と同じ名前またはパスの登録は `409` で拒否される。
4. **登録解除とディスク非破壊**
   1. `proj-a` を登録解除すると一覧から消えるが、`/tmp/ws-a` ディレクトリおよび `.tern/` は削除されない。

---

## 5. テスト項目 (Testing for the Requirements)

### 5.1 要件と検証テストの対応表

| 要件 ID | 検証内容 | テスト種別 | 対象ファイル / 検証手段 |
| --- | --- | --- | --- |
| REQ-R1 | YAML 読込・原子的書込・ファイル未存在時の空起動 | Go 単体テスト | `features/web/internal/workspaces/store_test.go` |
| REQ-R2 | `GET`/`POST`/`DELETE /api/web/workspaces` の CRUD と認証保護 | Go 単体テスト + 統合テスト | `features/web/internal/workspaces/handler_test.go`、`tests/integration/web/web_workspaces_test.go` |
| REQ-R3 | 相対パス 400、重複 409、不正名 400 | Go 単体テスト | `features/web/internal/workspaces/handler_test.go` |
| REQ-R4 | 一覧表示・選択切替・登録・解除の UI 動作 | フロントエンド単体テスト | `features/web/web/src/App.test.tsx`、`features/web/web/src/api/workspaces.test.ts` |

### 5.2 ビルド・全体検証

1. **全体ビルド＋単体テスト（Go ルート・フロントエンド・各 feature）**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **統合テスト（`web` ワークスペース登録・永続化・切替）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "TestWebWorkspaces"
   ```

3. **統合テスト（既存機能のリグレッション確認）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "repo,agentd,web"
   ```
