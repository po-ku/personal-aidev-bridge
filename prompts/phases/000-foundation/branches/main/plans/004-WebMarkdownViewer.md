# 004-WebMarkdownViewer

> **Source Specification**: [004-WebMarkdownViewer.md](../ideas/004-WebMarkdownViewer.md)
> **前提**: `features/web`（Go, `auth.Guard`, `internal/workspaces`, `internal/skills`）、SPA `features/web/web`（React 19 + Vite + vitest）、統合テスト `tests/integration/web`（`startWebWithWorkspacesFile` / `loggedInClient`）
> **仮決定（backlog）**: 閲覧範囲 — `backlog:e5c54bb8-4151-4539-9d88-54a13a2ae719` / ライブラリ同梱＋遅延ロード — `backlog:3a670297-7362-46db-8937-e4e1f64f8027` / 生 HTML 無効化 — `backlog:56de374b-3bde-4467-99d7-b33a7a72555f`
> **本計画対象外**: REQ-MO1〜MO5（目次・自動更新・md 内相対リンク遷移・シンタックスハイライト・相対画像配信）

## Goal Description

登録済みワークスペース配下の `.md` を、Web（SPA）から **読み取り専用・HTML レンダリング（GFM）・Mermaid 図の SVG 描画** で閲覧できるようにする。

- Go（`features/web`）に新規パッケージ `internal/markdown` を追加し、`GET /api/web/markdown`（本文）と `GET /api/web/markdown/files`（一覧）を `auth.Guard` 配下に提供する。パストラバーサル／symlink 脱出／非 `.md`／除外ディレクトリ／サイズ上限／未登録ワークスペースをサーバで拒否する。
- SPA に Markdown ビューア（オーバーレイ）を追加し、入口を 3 つ（メニューの md 一覧、チャット内 md パスのリンク化、deep-link `?work_dir=&md=`）用意する。生 HTML は描画せず、Mermaid は `securityLevel: "strict"` で動的 import により遅延ロードする。
- `agentd` は変更しない。

## User Review Required

> **承認済み（2026-12-15）**: 以下 1〜6 はすべて利用者が承認した。計画どおり実装する。

1. **E2E（Playwright）を計画に含めない**。`tests/e2e/` は空のプレースホルダで E2E 基盤が無く（far-knowledge `security-boundary`: 別仕様で導入するまで placeholder）、本計画で基盤を作るのは範囲外。代替として、(a) API は実プロセス（`bin/web`）の Go 統合テスト、(b) 画面は `App.test.tsx` / コンポーネントの vitest（検証シナリオ 1〜5 を 1 対 1 で対応）で自動化する。
2. **Mermaid の実描画は jsdom で検証できない**（`getBBox` 等が無い）。単体テストでは `vi.mock("mermaid")` を用い、(i) `securityLevel: "strict"` で初期化していること、(ii) 返った SVG を表示すること、(iii) 例外時のフォールバック、を確認する。実ブラウザでの描画は、補助的な 1 回の目視スモーク（Step 14）で確認し、総合判定では ⚠️ 条件付きとして残る可能性がある。E2E 基盤の別仕様化を推奨。
3. **画像は描画しない**（`![alt](url)` は `[画像: alt]` のプレースホルダ表示）。外部 URL 画像の自動取得（閉域でのリクエスト・トラッキング）を避けるため。仕様 REQ-M4 の「相対パスは無視または非表示可」を外部 URL にも広げる判断。相対画像配信は REQ-MO5（別仕様）。
4. **リンクの扱い**: `http(s)` のみ実リンク（`target="_blank" rel="noopener noreferrer"`）。相対リンク・`#` アンカーは文字として表示（MO3/MO1 未実装のため遷移先が無い）。`mailto:` も許可しない（仕様 REQ-M6 の許可リストどおり）。
5. **deep-link の「未ログインならログイン後に遷移」は実現しない**。既存の `auth.Guard` は未ログインを `/login` へ 303、ログイン後は常に `/` へ戻す（クエリを保持しない。既存の `?work_dir=&session=` deep-link と同じ挙動）。ログイン済みで開く場合のみ deep-link が機能する。仕様書の検証シナリオ 5 のカッコ書きを Documentation で修正する。ログイン後遷移（`next` 保持）が必要なら別仕様。
6. **API のレスポンス形式は JSON**（`{path, content, size, mod_time}`）。仕様の「本文（生テキスト）を返す」は `content` フィールドが生テキスト、の意で解釈。既存の `apiRequest`（JSON 前提）を再利用できる。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-M1: `GET /api/web/markdown`（Guard 配下、`.md` のみ、404/400、登録済みのみ、サイズ上限 413） | §1 `internal/markdown/handler.go`、§2 `main.go` 配線、§4 統合 `TestWebMarkdownGetAndList` / `TestWebMarkdownRejects` |
| REQ-M2: パストラバーサル・symlink 脱出拒否、`.git`/`node_modules` 除外 | §1 `internal/markdown/resolve.go`（`Resolve`）、`resolve_test.go` |
| REQ-M3: `GET /api/web/markdown/files`（更新時刻の新しい順、REQ-M2 の除外・登録検証を共有） | §1 `internal/markdown/list.go`（`List`）、`handler.go` |
| REQ-M4: GFM を HTML としてレンダリング、ソース表示切替 | §5 `MarkdownRenderer.tsx` / `MarkdownViewer.tsx` |
| REQ-M5: ```` ```mermaid ```` を SVG 描画、構文エラー時のフォールバック、テーマ配色 | §5 `MermaidBlock.tsx`（`prefers-color-scheme` で `dark`/`default`） |
| REQ-M6: 生 HTML 無効化、Mermaid `strict`、リンクは http/https/相対のみ（`javascript:` 拒否） | §5 `markdownUrl.ts`（`safeUrlTransform`）、`MarkdownRenderer.tsx`（`components.a`/`img`）、`MermaidBlock.tsx` |
| REQ-M7(a): md 一覧から開く | §6 `MdFileList.tsx`、`App.tsx` メニューボタン `md-list-open` |
| REQ-M7(b): チャット内 md パスのリンク化 | §6 `markdownPaths.ts`、`MessageBody.tsx`、`ChatView.tsx` |
| REQ-M7(c): deep-link `?work_dir=&md=` | §6 `launchParams.ts`、`App.tsx` `applyLaunchParams` |
| REQ-M7: ビューアを閉じても ChatView を再マウントしない | §6 `App.tsx`（オーバーレイ描画、ChatView は兄弟のまま常時マウント）＋ `App.test.tsx` |
| REQ-M8: ライブラリ同梱（CDN 不使用）＋ Mermaid 遅延ロード | §3 `package.json`/lock、§5 `MermaidBlock.tsx`（`import("mermaid")`）、§4 統合 `TestWebMarkdownBundleSplit` |
| 制約: `.md` 以外・編集・`agentd` 変更・新認証は対象外 | 変更範囲外（API は GET のみ、`agentd` 無変更） |
| 検証シナリオ 1（一覧→render） | `App.test.tsx`「opens markdown list and renders…」＋ `MarkdownViewer.test.tsx` |
| 検証シナリオ 2（Mermaid 図） | `MermaidBlock.test.tsx`（モック）＋ Step 14 目視スモーク |
| 検証シナリオ 3（Mermaid 構文エラー） | `MermaidBlock.test.tsx` / `MarkdownRenderer.test.tsx` |
| 検証シナリオ 4（チャット導線／閉じても維持） | `ChatView.test.tsx`、`App.test.tsx` |
| 検証シナリオ 5（deep-link） | `launchParams.test.ts`、`App.test.tsx`（ログイン後遷移は User Review 5） |
| 検証シナリオ 6（セキュリティ） | `resolve_test.go`、`handler_test.go`、統合 `TestWebMarkdownRejects`、`MarkdownRenderer.test.tsx` |
| 検証シナリオ 7（回帰） | `build.sh` 全体＋統合 `WebSkills\|WebWorkspaces\|WebChat\|WebOpenFollow` |
| REQ-MO1〜MO5 | **本計画では実装しない**（仕様の任意要件。YAGNI） |

## Proposed Changes

依存関係順・**テスト先行（TDD）**。各節で `_test` を実装より先に書き、レッド（失敗理由が「機能がまだ無い」こと）を確認してから本番コードを足す。コード内コメントは英語。

### 1. Go: `features/web/internal/markdown`（新規パッケージ）

#### [NEW] `features/web/internal/markdown/resolve_test.go`

*   **Description**: `Resolve` の安全性をテーブル駆動で固定する（末端の関数から確認する）。
*   **Technical Design（テストヘルパ）**:
    ```go
    // newRoot creates a work_dir with:
    //   a.md, docs/a.md, docs/UPPER.MD, docs/notes.txt, docs/page.mdx,
    //   .git/x.md, node_modules/p/README.md, docs/node_modules/x.md,
    //   dir.md/ (a directory)
    // and a sibling "outside" dir with secret.md and sub/s.md.
    func newRoot(t *testing.T) (root, outside string)
    ```
*   **ケース（`TestResolve`）**:

    | 名前 | 入力 `rel` | 期待 |
    | :--- | :--- | :--- |
    | ok_top | `a.md` | OK, `Rel=="a.md"` |
    | ok_nested | `docs/a.md` | OK |
    | ok_cleaned | `./docs/../docs/a.md` | OK, `Rel=="docs/a.md"` |
    | ok_upper_ext | `docs/UPPER.MD` | OK（拡張子は大小無視） |
    | empty | `` | `ErrInvalidPath` |
    | absolute | `/etc/passwd`、`<root>/a.md`（絶対） | `ErrInvalidPath` |
    | dotdot | `../a.md`、`docs/../../a.md` | `ErrInvalidPath` |
    | nul | `a\x00.md` | `ErrInvalidPath` |
    | not_md | `docs/notes.txt`、`docs/page.mdx`、`noext` | `ErrInvalidPath` |
    | excluded_git | `.git/x.md` | `ErrInvalidPath` |
    | excluded_nm | `node_modules/p/README.md`、`docs/node_modules/x.md` | `ErrInvalidPath` |
    | missing | `missing.md` | `ErrNotFound` |
    | directory | `dir.md` | `ErrNotFound`（通常ファイルでない） |
    | symlink_file_out | `link-out.md` → `<outside>/secret.md` | `ErrOutsideRoot` |
    | symlink_dir_out | `linkdir/s.md`（`linkdir` → `<outside>/sub`） | `ErrOutsideRoot` |
    | symlink_in_ok | `link-in.md` → `docs/a.md` | OK, `Abs` は `docs/a.md` の実体 |
    | symlink_to_git | `link-git.md` → `.git/x.md` | `ErrInvalidPath`（実体の相対パスで除外を再検査） |
    | symlink_to_txt | `link-txt.md` → `docs/notes.txt` | `ErrInvalidPath`（実体の拡張子を再検査） |
    | root_is_symlink | `workDir` 自体が symlink（実ルートへ） | `a.md` が OK |
    | missing_root | 存在しない `workDir` | `ErrNotFound` |
    | too_large | 2 MiB + 1 バイトの `big.md` | `ErrTooLarge` |
    | exactly_max | ちょうど 2 MiB の `max.md` | OK |

*   **検証**: エラーは `errors.Is`。成功時は `Target.Abs` を `filepath.EvalSymlinks` した期待値と比較（macOS の `/var`→`/private/var` 対策）。

#### [NEW] `features/web/internal/markdown/list_test.go`

*   **ケース**:
    1. `TestList_FiltersAndSorts`: `a.md`（mtime 古）、`docs/b.md`（新）、`docs/c.MD`、`notes.txt`、`.git/x.md`、`node_modules/p/r.md`、`link.md`（symlink）を置き、`os.Chtimes` で mtime を固定。結果は `docs/b.md` が先頭（新しい順）、`.git`/`node_modules`/`notes.txt`/symlink は含まれない。`Path` は `/` 区切り。
    2. `TestList_SameMTimeSortedByPath`: mtime 同一なら `Path` 昇順。
    3. `TestList_Truncated`: `MaxListEntries` を超える件数を作る代わりに、パッケージ変数 `maxListEntries`（テストで差し替え可能な `var`）を 3 に下げ、5 ファイル作成 → `len(Files)==3 && Truncated`。
    4. `TestList_EmptyAndMissingRoot`: md が無い → `Files` は空スライス（nil でなく `[]`、JSON で `[]`）、存在しないルート → `ErrNotFound`。
    5. `TestList_SkipsSymlinkDirs`: ルート外を指す symlink ディレクトリ内の md を列挙しない。

#### [NEW] `features/web/internal/markdown/handler_test.go`

*   **Technical Design（テストヘルパ）**:
    ```go
    func newHandler(t *testing.T, registered ...string) http.Handler {
        return NewHandler(func(workDir string) (bool, error) {
            for _, r := range registered {
                if filepath.Clean(r) == filepath.Clean(workDir) { return true, nil }
            }
            return false, nil
        })
    }
    ```
*   **ケース（`httptest.NewRecorder`）**:

    | 名前 | リクエスト | 期待 |
    | :--- | :--- | :--- |
    | get_ok | `GET /api/web/markdown?work_dir=<root>&path=docs/a.md` | 200, `Content-Type: application/json`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, JSON `path=="docs/a.md"`, `content` が書いた本文と一致, `size` 一致, `mod_time` が RFC3339 |
    | list_ok | `GET /api/web/markdown/files?work_dir=<root>` | 200, `files[].path` の集合が期待どおり, `truncated==false` |
    | missing_work_dir | `work_dir` 無し | 400 |
    | relative_work_dir | `work_dir=rel` | 400 |
    | unregistered | 未登録 `work_dir` | 403（本文を返さない） |
    | registry_error | registered が error | 500 |
    | missing_path | `path` 無し | 400 |
    | traversal | `path=../x.md` / 絶対 / `.git/x.md` / 非 md | 400 |
    | outside | symlink 脱出 | 403 |
    | not_found | `path=nope.md` | 404 |
    | too_large | 2 MiB 超 | 413 |
    | method | `POST` | 405 + `Allow: GET` |
    | unknown_path | `GET /api/web/markdown/other` | 404 |
    | no_path_leak | 400/403/404 の本文に `<root>` の絶対パスが含まれない | 含まれない |
    | no_trailing_slash | `GET /api/web/markdown/`（末尾 `/`） | 404（完全一致のみ） |

#### [NEW] `features/web/internal/markdown/resolve.go`

*   **Technical Design（データ構造・定数・エラー）**:
    ```go
    package markdown

    const (
        // MaxFileBytes is the largest markdown file the API will serve (2 MiB).
        MaxFileBytes int64 = 2 << 20
    )

    // maxListEntries caps the number of files returned by List (var so tests can lower it).
    var maxListEntries = 2000

    var (
        ErrInvalidPath = errors.New("invalid markdown path")      // -> 400
        ErrOutsideRoot = errors.New("path escapes work_dir")      // -> 403
        ErrNotFound    = errors.New("markdown file not found")    // -> 404
        ErrTooLarge    = errors.New("markdown file too large")    // -> 413
    )

    // excludedDirs are never listed or served, at any depth.
    var excludedDirs = map[string]struct{}{".git": {}, "node_modules": {}}

    // Target is a resolved, validated markdown file.
    type Target struct {
        Abs     string    // real path after symlink resolution (inside the real root)
        Rel     string    // slash-separated path relative to the real root
        Size    int64
        ModTime time.Time
    }

    // Resolve validates rel against workDir and returns the target file.
    func Resolve(workDir, rel string) (Target, error)
    ```
*   **Logic（`Resolve`、仕様 REQ-M2 を具体化）**:
    1. `rel == ""`、`strings.ContainsRune(rel, 0)`、`filepath.IsAbs(rel)`、`strings.HasPrefix(rel, "/")` → `ErrInvalidPath`。
    2. `clean := filepath.Clean(filepath.FromSlash(rel))`。`clean == ".."` または `HasPrefix(clean, ".."+string(filepath.Separator))` → `ErrInvalidPath`。`clean == "."` → `ErrInvalidPath`。
    3. `strings.ToLower(filepath.Ext(clean)) != ".md"` → `ErrInvalidPath`。
    4. `hasExcludedSegment(clean)`（セパレータで分割し、いずれかが `excludedDirs` に含まれる）→ `ErrInvalidPath`。
    5. `rootReal, err := filepath.EvalSymlinks(filepath.Clean(workDir))`。`os.IsNotExist` → `ErrNotFound`、その他は wrap して返す（ハンドラで 500）。
    6. `real, err := filepath.EvalSymlinks(filepath.Join(rootReal, clean))`。`os.IsNotExist` → `ErrNotFound`。
    7. `relReal, err := filepath.Rel(rootReal, real)`。`err != nil`、`relReal == ".."`、`HasPrefix(relReal, ".."+sep)` → `ErrOutsideRoot`。
    8. 実体に対して手順 3・4 を `relReal` で再検査（`.md` 以外／除外ディレクトリ → `ErrInvalidPath`）。
    9. `info, err := os.Stat(real)`。`!info.Mode().IsRegular()` → `ErrNotFound`。`info.Size() > MaxFileBytes` → `ErrTooLarge`。
    10. `Target{Abs: real, Rel: filepath.ToSlash(relReal)… }` を返す。ただし `Rel` は **要求パス由来**ではなく実体由来の `relReal`（symlink 経由でも実体の場所を示す）。呼び出し側（ハンドラ）の `path` 応答には、要求どおりの `filepath.ToSlash(clean)` を返す（UI 表示の一貫性）。
*   補助: `func hasExcludedSegment(rel string) bool`。

#### [NEW] `features/web/internal/markdown/list.go`

*   **Technical Design**:
    ```go
    // FileEntry is one markdown file in a workspace listing.
    type FileEntry struct {
        Path    string `json:"path"`     // slash-separated, relative to work_dir
        Size    int64  `json:"size"`
        ModTime string `json:"mod_time"` // RFC3339 (UTC)
    }

    // ListResult is the response body of GET /api/web/markdown/files.
    type ListResult struct {
        Files     []FileEntry `json:"files"`
        Truncated bool        `json:"truncated"`
    }

    func List(workDir string) (ListResult, error)
    ```
*   **Logic**:
    1. `rootReal := EvalSymlinks(Clean(workDir))`（不存在 → `ErrNotFound`）。
    2. `filepath.WalkDir(rootReal, fn)`:
       - `err != nil` のとき: `d != nil && d.IsDir()` → `filepath.SkipDir`、それ以外 → `nil`（読めないものは無視）。ルート自身のエラーのみ返す。
       - `d.Type()&fs.ModeSymlink != 0` → スキップ（ディレクトリ symlink は辿らず、ファイル symlink も一覧に出さない）。
       - `d.IsDir()`: `excludedDirs` に含まれる名前 → `filepath.SkipDir`。
       - 通常ファイルで `strings.ToLower(filepath.Ext(name)) == ".md"` → `d.Info()` から `FileEntry` を追加。`len(entries) >= maxListEntries` に達したら `Truncated = true` として `filepath.SkipAll`。
    3. `slices.SortFunc`: `ModTime` 降順 → 同値は `Path` 昇順。`Files` は常に非 nil。

#### [NEW] `features/web/internal/markdown/handler.go`

*   **Technical Design**:
    ```go
    const (
        filePath = "/api/web/markdown"
        listPath = "/api/web/markdown/files"
    )

    // RegisteredFunc reports whether workDir is a registered workspace.
    type RegisteredFunc func(workDir string) (bool, error)

    // FileResponse is the response body of GET /api/web/markdown.
    type FileResponse struct {
        Path    string `json:"path"`     // requested path, cleaned, slash-separated
        Content string `json:"content"`  // raw markdown text
        Size    int64  `json:"size"`
        ModTime string `json:"mod_time"` // RFC3339 (UTC)
    }

    // NewHandler serves GET /api/web/markdown and GET /api/web/markdown/files.
    func NewHandler(registered RegisteredFunc) http.Handler
    ```
*   **Logic**:
    1. `r.URL.Path` が `filePath` / `listPath` 以外 → `http.NotFound`。
    2. `r.Method != GET` → `Allow: GET` + 405。
    3. `work_dir` が空／非絶対 → 400 `work_dir must be an absolute path`。
    4. `registered(workDir)` が error → ログ（`log.Printf("markdown: registry lookup failed: %v", err)`、本文・パスは出さない）して 500。`false` → 403 `work_dir is not a registered workspace`。
    5. 共通ヘッダ: `Cache-Control: no-store`、`X-Content-Type-Options: nosniff`。
    6. `listPath` → `List(workDir)` → 200 JSON。
    7. `filePath` → `path := r.URL.Query().Get("path")`（空 → 400 `path is required`）→ `Resolve` → 本文読取:
       ```go
       f, err := os.Open(t.Abs)
       // ...
       data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
       if int64(len(data)) > MaxFileBytes { 413 }
       ```
       → 200 JSON（`Content` は `string(data)`）。
    8. エラー写像 `statusFor(err)`: `ErrInvalidPath`→400、`ErrOutsideRoot`→403、`ErrNotFound`→404、`ErrTooLarge`→413、その他→500（ログのみ。応答は `internal error`）。応答本文はセンチネルの固定文言のみ（絶対パスを含めない）。

---

### 2. Go: 登録ワークスペース照会と配線

#### [MODIFY] `features/web/internal/workspaces/store_test.go`

*   **ケース（`TestStore_Contains`、テーブル駆動）**: 登録 `/ws/a` を前提に、`/ws/a` → true、`/ws/a/`（末尾スラッシュ）→ true、`/ws/a/../a` → true、`/ws/b` → false、`/ws/a/sub` → false、`""` → false、登録ファイルが無い → false かつ error なし。

#### [MODIFY] `features/web/internal/workspaces/store.go`

*   **Technical Design**:
    ```go
    // Contains reports whether path (cleaned) equals a registered workspace path.
    func (s *Store) Contains(path string) (bool, error)
    ```
*   **Logic**: `items, err := s.List()`、`target := filepath.Clean(path)`、`path == ""` は false、各 `filepath.Clean(w.Path) == target` なら true。

#### [MODIFY] `features/web/main.go`

*   **Logic**:
    ```go
    wsStore := workspaces.NewStore(cfg.WorkspacesPath)
    wsHandler := workspaces.NewHandler(wsStore)
    mdHandler := markdown.NewHandler(wsStore.Contains)
    // ...
    mux.Handle("/api/web/markdown", guard.Middleware(mdHandler))
    mux.Handle("/api/web/markdown/files", guard.Middleware(mdHandler))
    ```
    既存の `workspaces.NewHandler(workspaces.NewStore(...))` を `wsStore` 共有に置換。`mux.Handle("/", ...)`（SPA catch-all）より前、`/api/web/skills` の隣に置く。import に `features/web/internal/markdown` を追加。他の設定キーは追加しない（上限は定数）。

---

### 3. SPA 依存の追加

#### [MODIFY] `features/web/web/package.json` / `package-lock.json`

*   **Logic**: 依存を追加（`npm ci` が通るよう lock を更新）。
    ```
    npm --prefix features/web/web install --save react-markdown@^10.1.0 remark-gfm@^4.0.1 mermaid@^12.4.1
    ```
    （計画のための作業手順であり、検証は `build.sh` で行う。）
*   CDN は使わない（REQ-M8）。`index.html` に外部 `<script>` を足さない。

#### [MODIFY] `features/web/web/vite.config.ts`

*   **Logic**: Mermaid の大きなチャンクで警告が出続けないよう `build.chunkSizeWarningLimit: 4000` を追加（初期バンドルの分離は §4 の統合テストで担保）。それ以外は変更しない。

---

### 4. 統合テスト（`bin/web` 実プロセス）

#### [NEW] `tests/integration/web/web_markdown_test.go`

*   **Description**: Guard 配下の実 HTTP で REQ-M1〜M3・M8 を固定する。ヘルパは `startWebWithWorkspacesFile` / `loggedInClient` を再利用。ワークスペース登録は、起動前に YAML を直書き（`workspaces:\n  - name: ws\n    path: <root>\n`）。
*   **共通フィクスチャ**: `t.TempDir()` に `README.md`、`docs/sample.md`、`docs/old.md`（`Chtimes` で古く）、`notes.txt`、`.git/hidden.md`、`node_modules/p/README.md`、`link-out.md`（→ ルート外の `secret.md`）、`linkdir`（→ ルート外ディレクトリ）、`big.md`（2 MiB + 1）。
*   **ケース**:
    1. `TestWebMarkdownGetAndList`:
       - ログイン済みで `files` → `README.md`・`docs/sample.md`・`docs/old.md` を含み、`docs/sample.md` が `docs/old.md` より前、`.git`/`node_modules`/`notes.txt`/`link-out.md` を含まない。
       - `GET markdown?path=docs/sample.md` → 200、`content` がディスクの内容と完全一致、`size` 一致。
    2. `TestWebMarkdownRejects`（テーブル駆動）: トークン無しクライアントで `files` と `markdown` → 401（本文なし）。ログイン済みで、`path=../x.md`・`path=/etc/passwd`・`.git/hidden.md`・`node_modules/p/README.md`・`notes.txt` → 400、`link-out.md`・`linkdir/s.md` → 403、`nope.md` → 404、`big.md` → 413、未登録 `work_dir`（別の TempDir）→ 403、`work_dir=relative` → 400、`POST` → 405。いずれも応答本文に `secret.md` の中身が現れない。
    3. `TestWebMarkdownBundleSplit`（REQ-M8）:
       - `features/web/web/dist/index.html` から entry の `<script type="module" src="/assets/index-….js">` を取り出す。
       - entry JS が Mermaid の識別文字列（実装時に実ビルドの `dist/assets/*.js` を確認して決める。第一候補 `mermaidAPI`。分離されているチャンクにあり、entry に無い文字列を採用）を含まない。
       - entry 以外の `dist/assets/*.js` のいずれかがその識別文字列を含む（= Mermaid が別チャンク）。
       - 判定に使う文字列が確定できない場合の代替: entry JS < 1.5 MiB かつ最大の非 entry チャンク > 500 KiB。どちらを使ったかをテストのコメント（英語）に残す。
       - `dist/index.html` が外部 origin の `<script src="http...">` を含まない（CDN 不使用）。

---

### 5. SPA: レンダリング部品（末端から）

#### [NEW] `features/web/web/src/markdownUrl.test.ts` → `markdownUrl.ts`

*   **ケース（`isSafeUrl`、テーブル駆動）**: `https://a.b/c` → true、`http://a.b` → true、`HTTP://A.B` → true、`docs/a.md` → true、`./a.md` → true、`#sec` → true、`javascript:alert(1)` → false、`JaVaScRiPt:alert(1)` → false、`data:text/html,x` → false、`vbscript:x` → false、`mailto:a@b` → false、`//evil.example/x`（scheme 相対）→ false、`""` → false、`  javascript:x`（先頭空白）→ false。
*   **Technical Design**:
    ```ts
    // isSafeUrl allows only http(s) and scheme-less relative references.
    export function isSafeUrl(url: string): boolean;
    // safeUrlTransform is the react-markdown urlTransform: unsafe URLs become "".
    export function safeUrlTransform(url: string): string;
    // isExternalHttpUrl is true for absolute http(s) URLs (rendered as real links).
    export function isExternalHttpUrl(url: string): boolean;
    ```
*   **Logic**: `trimmed = url.trim()`; 空 → false。`//` 始まり → false。`/^[a-z][a-z0-9+.-]*:/i` に一致する場合のみ scheme あり → `^https?:` のときだけ true。scheme が無ければ true。

#### [NEW] `features/web/web/src/components/MermaidBlock.test.tsx` → `MermaidBlock.tsx`

*   **Test 準備**:
    ```ts
    vi.mock("mermaid", () => ({ default: { initialize: vi.fn(), render: vi.fn() } }));
    ```
*   **ケース**:
    1. 成功: `render` が `{ svg: "<svg data-x='1'></svg>" }` を返す → `findByTestId("mermaid-diagram")` に `svg` が入る。待機中は `mermaid-pending` が出る。`initialize` が `expect.objectContaining({ startOnLoad: false, securityLevel: "strict" })` で呼ばれた。`render` の第 2 引数が `source`。
    2. 失敗: `render` が `Error("Parse error on line 2\n...")` を reject → `mermaid-error`（`role="alert"`）に「Mermaid の描画に失敗しました」と 1 行目のメッセージ、元の `source` が `<code>` に表示される。`mermaid-diagram` は存在しない。
    3. テーマ: `window.matchMedia` を `matches: true` で差し替え → `initialize` に `theme: "dark"`、`false`/未定義 → `"default"`。
    4. 直列化: 2 つの `MermaidBlock` を同時にマウント → `render` の呼び出しが重ならない（1 つ目の Promise 解決後に 2 つ目が開始）。
    5. 後始末: `render` 後、`document.getElementById("d" + id)` が残っていない（失敗時も `finally` で削除）。
    6. アンマウント後に解決しても state 更新しない（act 警告なし）。
*   **Technical Design**:
    ```tsx
    export type MermaidBlockProps = { source: string };
    export function MermaidBlock({ source }: MermaidBlockProps): JSX.Element;

    // Module-level queue: mermaid.render must not run concurrently.
    let renderChain: Promise<unknown> = Promise.resolve();
    let renderSeq = 0;

    function renderMermaid(source: string): Promise<string> {
      const id = `mermaid-${++renderSeq}`;
      const task = renderChain.then(async () => {
        const mermaid = (await import("mermaid")).default;
        mermaid.initialize({
          startOnLoad: false,
          securityLevel: "strict",
          theme: prefersDark() ? "dark" : "default",
        });
        try {
          const { svg } = await mermaid.render(id, source);
          return svg;
        } finally {
          document.getElementById(`d${id}`)?.remove();
        }
      });
      renderChain = task.catch(() => undefined);
      return task;
    }
    ```
*   **Logic**: `useEffect([source])` で `renderMermaid` を呼び、`cancelled` フラグで古い結果を捨てる。状態は `pending | ready(svg) | error(message)`。`ready` は `<div className="mermaid-diagram" data-testid="mermaid-diagram" dangerouslySetInnerHTML={{ __html: svg }} />`（SVG は Mermaid の strict モードがサニタイズしたもの。他の入力は流し込まない）。`prefersDark()` は `typeof window.matchMedia === "function" && window.matchMedia("(prefers-color-scheme: dark)").matches`。

#### [NEW] `features/web/web/src/components/MarkdownRenderer.test.tsx` → `MarkdownRenderer.tsx`

*   **Test 準備**: `MermaidBlock` は実物を使い `mermaid` をモック（上記）。
*   **ケース**:
    1. 構造: `# T`、段落、`- a`、`1. b`、`> q`、`` `code` ``、フェンスコード、`[l](https://x.y)` → それぞれ `h1`・`p`・`ul>li`・`ol>li`・`blockquote`・`code`・`pre>code`・`a[href]`。生の `#` や `|---|` が本文テキストに現れない。
    2. GFM: 表 → `table/thead/tbody`、`~~x~~` → `del`、`- [x] done` → `input[type=checkbox][disabled]`。
    3. Mermaid: ```` ```mermaid\nflowchart LR; A-->B\n``` ```` → `MermaidBlock` が描画され（`findByTestId("mermaid-diagram")`）、`pre` に包まれない。通常のフェンス（```` ```go ````）は `pre>code`。
    4. 生 HTML 無効: `<script>alert(1)</script>`、`<img src=x onerror="alert(1)">`、`<b onclick="x()">b</b>` → `container.querySelector("script")`・`img`・`[onerror]`・`[onclick]` が `null`、テキストとして `<script>alert(1)</script>` が見える。
    5. リンク: `[x](javascript:alert(1))` → `a` が無く `span.md-link-disabled` のみ。`[ok](https://example.com)` → `a` に `target="_blank"`・`rel="noopener noreferrer"`。`[rel](docs/a.md)`・`[hash](#sec)` → `span.md-link-disabled`（`a` ではない）。`<https://auto.link>` も `a`。
    6. 画像: `![alt text](https://e.example/i.png)`・`![](rel.png)` → `img` 要素が存在しない。`md-image-placeholder` に `[画像: alt text]` / `[画像]`。
    7. 空文字: 例外なく空のコンテナ。
*   **Technical Design**:
    ```tsx
    import ReactMarkdown from "react-markdown";
    import remarkGfm from "remark-gfm";

    export type MarkdownRendererProps = { source: string };

    export function MarkdownRenderer({ source }: MarkdownRendererProps) {
      return (
        <div className="md-rendered" data-testid="md-rendered">
          <ReactMarkdown
            remarkPlugins={[remarkGfm]}
            urlTransform={safeUrlTransform}
            components={mdComponents}
          >
            {source}
          </ReactMarkdown>
        </div>
      );
    }
    ```
    `rehype-raw` は使わない（生 HTML は react-markdown が text として扱う）。
*   **`mdComponents`**:
    - `a({ href, children })`: `href && isExternalHttpUrl(href)` → `<a href target="_blank" rel="noopener noreferrer">`、それ以外 → `<span className="md-link-disabled">{children}</span>`。
    - `img({ alt })`: `<span className="md-image-placeholder" data-testid="md-image-placeholder">[画像{alt ? `: ${alt}` : ""}]</span>`。
    - `pre({ node, children })`: `node?.children?.[0]` が `tagName === "code"` かつ `properties.className` に `language-mermaid` を含む → `<>{children}</>`（`pre` で包まない）。それ以外 → `<pre>{children}</pre>`。
    - `code({ className, children })`: `/language-mermaid/.test(className ?? "")` → `<MermaidBlock source={String(children).replace(/\n$/, "")} />`、それ以外 → `<code className={className}>{children}</code>`。

---

### 6. SPA: API・ビューア・入口

#### [NEW] `features/web/web/src/api/markdown.test.ts` → `markdown.ts`

*   **ケース**（`api/skills.test.ts` と同形式、`fetch` スタブ）:
    1. `listMarkdownFiles("/ws a")` → `fetch` が `"/api/web/markdown/files?work_dir=%2Fws%20a"` で呼ばれ、JSON を返す。
    2. `getMarkdown("/ws", "docs/日本語.md")` → `"/api/web/markdown?work_dir=%2Fws&path=docs%2F%E6%97%A5%E6%9C%AC%E8%AA%9E.md"`。
    3. 404/413 → `ApiError`（`status` 保持）。
*   **Technical Design**:
    ```ts
    export type MarkdownFileEntry = { path: string; size: number; mod_time: string };
    export type MarkdownFileList = { files: MarkdownFileEntry[]; truncated: boolean };
    export type MarkdownDocument = { path: string; content: string; size: number; mod_time: string };

    export function listMarkdownFiles(workDir: string): Promise<MarkdownFileList>;
    export function getMarkdown(workDir: string, path: string): Promise<MarkdownDocument>;
    ```
    実装は `apiRequest` を使用（`fetch` 直接使用禁止の規約）。

#### [NEW] `features/web/web/src/markdownPaths.test.ts` → `markdownPaths.ts`

*   **Technical Design**:
    ```ts
    export type BodySegment =
      | { kind: "text"; text: string }
      | { kind: "mdpath"; text: string; path: string };

    // splitMarkdownPaths splits chat text into plain text and linkable workspace-relative .md paths.
    export function splitMarkdownPaths(content: string, workDir: string): BodySegment[];
    ```
*   **Logic**:
    - トークン正規表現: ``/[^\s"'`<>()[\]{}*|,;:!?]+\.md(?![\w-]|\.\w)/gi``。
    - 正規化（`path` を決める）: 先頭の `./` を除去。絶対パス（`/` 始まり）は `workDir + "/"` で始まる場合のみ接頭辞を除去して相対化、それ以外（ワークスペース外・`/etc/x.md` 等）はリンクにしない。`://` を含む・`~`/`@` 始まり・`..` セグメントを含む・`.git`/`node_modules` セグメントを含む・空 → リンクにしない（`text` セグメントのまま）。
    - 全体を連結すると元の `content` に戻る（`join(segments.map(s=>s.text)) === content`）。
*   **ケース（テーブル駆動）**:

    | 入力 | `workDir` | 期待 |
    | :--- | :--- | :--- |
    | `見て docs/a.md です` | `/ws` | `[text "見て ", mdpath docs/a.md, text " です"]` |
    | `` `docs/a.md` `` | `/ws` | バッククォートは text、中身が mdpath |
    | `**docs/a.md**` | `/ws` | `**` は text |
    | `[x](docs/a.md)` | `/ws` | `docs/a.md` が mdpath |
    | `/ws/docs/a.md` | `/ws` | `path == "docs/a.md"`、`text == "/ws/docs/a.md"` |
    | `/etc/a.md`、`https://x.y/a.md`、`../a.md`、`.git/x.md`、`node_modules/p/r.md` | `/ws` | リンクなし（全体が text 1 つ） |
    | `a.mdx`、`a.md.bak`、`readme.md-old` | `/ws` | リンクなし |
    | `docs/a.md.` / `docs/a.md,` / `docs/a.md:12` | `/ws` | 末尾記号を除いた `docs/a.md` が mdpath |
    | `a.md と b.md` | `/ws` | 2 つの mdpath |
    | `./a.md` | `/ws` | `path == "a.md"` |
    | 空文字・md なし | `/ws` | `[text]` のみ（空は空配列） |

#### [NEW] `features/web/web/src/components/MessageBody.tsx`（`ChatView.test.tsx` で検証）

*   **Technical Design**:
    ```tsx
    export type MessageBodyProps = {
      content: string;
      workDir: string;
      linkify: boolean;                       // true only for assistant messages
      onOpenMarkdown?: (path: string) => void;
    };
    export function MessageBody(props: MessageBodyProps): JSX.Element;
    ```
*   **Logic**: `linkify && onOpenMarkdown` のとき `splitMarkdownPaths` の `mdpath` を
    `<button type="button" className="md-path-link" data-testid="md-path-link" data-md-path={path} onClick={() => onOpenMarkdown(path)}>{text}</button>` で描画し、`text` はそのまま。外側の `<p className="chat-message-body" data-testid="chat-message-body">` は `ChatView` 側のまま（既存の `textContent` 断言を壊さない）。

#### [MODIFY] `features/web/web/src/components/ChatView.test.tsx` → `ChatView.tsx`

*   **追加ケース**:
    1. アシスタント本文 `仕様は docs/a.md にあります` → `md-path-link` が 1 つ、`textContent` は元の文と同一、クリックで `onOpenMarkdown("docs/a.md")`。
    2. ユーザー本文に同じパス → リンク化されない。
    3. `onOpenMarkdown` 未指定 → リンク化されない（既存テストの props は変更不要）。
    4. 絶対パス `/ws/docs/a.md`（`workDir="/ws"`）→ クリックで `"docs/a.md"`。
*   **Technical Design**: `ChatViewProps` に `onOpenMarkdown?: (path: string) => void` を追加。メッセージ本文の `{m.content}` を `<MessageBody content={m.content} workDir={workDir} linkify={m.role === "assistant"} onOpenMarkdown={onOpenMarkdown} />` に置換。SSE・`ToolBlock` の形は変更しない。

#### [NEW] `features/web/web/src/components/MarkdownViewer.test.tsx` → `MarkdownViewer.tsx`

*   **Test 準備**: `vi.mock("../api/markdown")`、`mermaid` モック。
*   **ケース**:
    1. 読み込み中表示 → 取得後 `md-rendered` に見出し（`h1`）・表（`table`）が描画され、生の `#`/`|---|` が出ない（検証シナリオ 1）。
    2. `md-source-toggle` を押すと `md-source`（`pre`、生テキスト）に切り替わり `md-rendered` が消える。再度押すと戻る。`aria-pressed` が追従。
    3. エラー: 404 → `md-viewer-error` に「ファイルが見つかりません」、413 → 「ファイルが大きすぎて表示できません」、403/400 → サーバ文言、その他 → 汎用文言。
    4. 401 → `onUnauthorized` が呼ばれる。
    5. `path` prop 変更で再取得し、古い応答（遅れて届く）で上書きしない。
    6. `onBack` ありのときだけ `md-viewer-back` が表示される。`md-viewer-close` で `onClose`。
    7. 本文に壊れた mermaid ブロックと見出しが同居 → `mermaid-error` と `h1` が共存（検証シナリオ 3）。
*   **Technical Design**:
    ```tsx
    export type MarkdownViewerProps = {
      workDir: string;
      path: string;
      onBack?: () => void;
      onClose: () => void;
      onUnauthorized: () => void;
    };
    export function MarkdownViewer(props: MarkdownViewerProps): JSX.Element;
    ```
    状態: `{ kind: "loading" } | { kind: "ready"; doc: MarkdownDocument } | { kind: "error"; message: string }` と `showSource: boolean`。`useEffect([workDir, path])` で取得（`cancelled` フラグ）。Test ID: `md-viewer-title`（`path` 表示）、`md-source-toggle`、`md-viewer-back`、`md-viewer-close`、`md-viewer-error`、`md-source`。

#### [NEW] `features/web/web/src/components/MdFileList.test.tsx` → `MdFileList.tsx`

*   **ケース**:
    1. 取得した一覧が `md-file-item` として新しい順（API の順序のまま）に並び、各行に `path` と更新時刻（`toLocaleString("ja-JP")`）が出る。
    2. `md-file-filter` に `sample` と入力 → 部分一致（大小無視）で絞られる。該当なし → `md-file-empty`。
    3. 項目クリックで `onSelect("docs/sample.md")`。
    4. `truncated: true` → `md-file-truncated`（「一部のみ表示」）。
    5. 空配列 → `md-file-empty`（「Markdown ファイルがありません」）。
    6. 401 → `onUnauthorized`、その他エラー → `role="alert"`。
*   **Technical Design**:
    ```tsx
    export type MdFileListProps = {
      workDir: string;
      onSelect: (path: string) => void;
      onClose: () => void;
      onUnauthorized: () => void;
    };
    ```
    Test ID: `md-file-list`（`ul`）、`md-file-item`（`button`）、`md-file-filter`、`md-file-empty`、`md-file-truncated`、`md-list-close`。

#### [MODIFY] `features/web/web/src/launchParams.test.ts` → `launchParams.ts`

*   **変更ケース**: 既存の `toEqual` に `markdown: null` を追加（`work_dir`/`session` のみ → `markdown: null`）。新規: `?work_dir=%2Fws&md=docs%2Fa.md` → `markdown: "docs/a.md"`、`md=` 空 → `null`、`md` のみ（`work_dir` 無し）→ `workDir: null, markdown: "docs/a.md"`。`clearLaunchParamsFromHistory` は変更なし。
*   **Technical Design**: `LaunchParams` に `markdown: string | null`（クエリキー `md`）を追加。

#### [MODIFY] `features/web/web/src/App.test.tsx` → `App.tsx`

*   **Test 準備**: 既存の `vi.mock` 群に `vi.mock("./api/markdown", () => ({ listMarkdownFiles: vi.fn(), getMarkdown: vi.fn() }))` と `vi.mock("mermaid", …)` を追加。`beforeEach` の `vi.resetAllMocks()` の後に既定値を設定。
*   **追加ケース（検証シナリオ 1・4・5 に対応）**:
    1. `opens markdown list from the nav menu and renders a selected file`: ワークスペース切替（ready）→ メニューの `md-list-open` → オーバーレイ `md-viewer` が出て `listMarkdownFiles("/ws-a")` が呼ばれる → `md-file-item` を押す → `getMarkdown("/ws-a", "docs/sample.md")` が呼ばれ `h1`・`table` が描画される。
    2. `md-list-open` は workspace 未選択（`state.kind !== "ready"`）で `disabled`。
    3. `opens viewer from an assistant md path and keeps chat state`: セッション選択 → 履歴にアシスタント本文 `docs/sample.md` → `md-path-link` を押す → `md-viewer` が開く。`chat-input` に入力済みの文字がある状態で開く → `md-viewer-close` → `chat-input` の値が保持され、`getSessionHistory` が再度呼ばれていない（ChatView が再マウントされていない）。`Escape` でも閉じる。
    4. `opens viewer via deep link`: `?work_dir=%2Fws-a&md=docs%2Fsample.md`（登録済み）→ `md-viewer` が開き `getMarkdown` が呼ばれる。`session` 併用でもチャットが開く。`clearLaunchParamsFromHistory` 後に `location.search` が空。
    5. 未登録ワークスペースの deep-link → 既存の `launch-error` が出て、ビューアは開かない。
    6. ビューア内で 401 → ログイン画面（`state.kind === "login"`）。
    7. 一覧から開いた場合の `md-viewer-back` で一覧に戻る。直接開いた場合は `md-viewer-back` が無い。
    8. 回帰: 既存の App テストがすべて通る（`markdown: null` の `LaunchParams` 変更に追従）。
*   **Technical Design**:
    ```tsx
    type ViewerState =
      | { kind: "closed" }
      | { kind: "list"; workDir: string }
      | { kind: "file"; workDir: string; path: string; fromList: boolean };

    const [viewer, setViewer] = useState<ViewerState>({ kind: "closed" });
    ```
*   **Logic**:
    - メニュー（`nav-menu` 内、Push セクションの後）に `<section aria-label="Markdown"><button type="button" data-testid="md-list-open" disabled={state.kind !== "ready"} onClick={() => { setNavOpen(false); setViewer({ kind: "list", workDir: state.workDir }); }}>Markdown 一覧</button></section>`（`state.kind === "ready"` のときだけ `workDir` を参照）。
    - `ChatView` に `onOpenMarkdown={(path) => setViewer({ kind: "file", workDir: state.workDir, path, fromList: false })}` を渡す。`ChatView` は従来どおり `selectedSession && state.kind === "ready"` で描画（ビューアの有無に関係なくマウントしたまま）。
    - オーバーレイ（`<main>` 内、`ChatView` の後・`#page-bottom` の前）:
      ```tsx
      {viewer.kind !== "closed" && (
        <div className="md-overlay" role="dialog" aria-modal="true" aria-label="Markdown ビューア" data-testid="md-viewer">
          {viewer.kind === "list" ? (
            <MdFileList workDir={viewer.workDir}
              onSelect={(path) => setViewer({ kind: "file", workDir: viewer.workDir, path, fromList: true })}
              onClose={() => setViewer({ kind: "closed" })}
              onUnauthorized={() => setState({ kind: "login" })} />
          ) : (
            <MarkdownViewer key={`${viewer.workDir}\u0000${viewer.path}`} workDir={viewer.workDir} path={viewer.path}
              onBack={viewer.fromList ? () => setViewer({ kind: "list", workDir: viewer.workDir }) : undefined}
              onClose={() => setViewer({ kind: "closed" })}
              onUnauthorized={() => setState({ kind: "login" })} />
          )}
        </div>
      )}
      ```
    - `useEffect([viewer.kind])`: `viewer.kind !== "closed"` の間 `window` の `keydown`（`Escape`）で `setViewer({ kind: "closed" })`。
    - `applyLaunchParams`: `parseLaunchParams` の戻りから `markdown` を取得。登録済み確認の**直後**（`listSessions` より前）に `if (markdown) setViewer({ kind: "file", workDir, path: markdown, fromList: false }); else setViewer({ kind: "closed" });`。これにより agentd 不調時も md を閲覧できる。
    - `App.tsx` は 842 行で 800 行目安を超えているため、ビューア関連の JSX は `MarkdownOverlay` 小コンポーネント（`src/components/MarkdownOverlay.tsx`、props: `viewer`・`setViewer`・`onUnauthorized`）に切り出して `App.tsx` の増分を最小限にする。

#### [MODIFY] `features/web/web/src/styles.css`

*   **Logic**（クラスのみ。`style` 属性は使わない）:
    ```css
    .md-overlay { position: fixed; inset: 0; z-index: 20; overflow: auto; padding: 0.75rem; background: Canvas; color: CanvasText; box-sizing: border-box; }
    .md-viewer-header { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; }
    .md-viewer-header h2 { flex: 1 1 auto; margin: 0; font-size: 1rem; overflow-wrap: anywhere; }
    .md-viewer-header button { min-height: 44px; min-width: 44px; font: inherit; }
    .md-rendered { overflow-wrap: anywhere; line-height: 1.6; }
    .md-rendered pre { overflow: auto; padding: 0.5rem; border: 1px solid #ccc; }
    .md-rendered table { border-collapse: collapse; display: block; overflow-x: auto; }
    .md-rendered th, .md-rendered td { border: 1px solid #ccc; padding: 0.25rem 0.5rem; }
    .md-rendered blockquote { margin: 0.5rem 0; padding-left: 0.75rem; border-left: 3px solid #ccc; }
    .md-source { white-space: pre-wrap; overflow-wrap: anywhere; }
    .md-link-disabled, .md-image-placeholder { text-decoration: underline dotted; opacity: 0.8; }
    .md-path-link { font: inherit; padding: 0; border: 0; background: transparent; text-decoration: underline; cursor: pointer; color: LinkText; }
    .mermaid-diagram { overflow: auto; }
    .mermaid-diagram svg { max-width: 100%; height: auto; }
    .md-file-item { display: block; width: 100%; min-height: 44px; text-align: left; font: inherit; }
    ```
    （`Canvas`/`CanvasText`/`LinkText` のシステムカラーでダーク／ライトに追従。）

---

## Step-by-Step Implementation Guide

> 規約: 検証は `scripts/process/build.sh` / `integration_test.sh` のみ。レッド確認のための途中実行は `--skip-frontend`（Go のみ）で行い、最終検証はフラグ無し。

### Phase A: Go（バックエンド）

1. **依存確認・ブランチ状態**: `scripts/process/build.sh --skip-frontend` が現状グリーンであることを確認（ベースライン）。
2. **Go 単体テスト（レッド）**: `internal/markdown/resolve_test.go`・`list_test.go`・`handler_test.go`、`internal/workspaces/store_test.go`（`TestStore_Contains`）を書く。`scripts/process/build.sh --skip-frontend` を実行し、コンパイルエラー（`undefined: Resolve` 等）＝「機能がまだ無い」ことで失敗するのを確認（記録: レッド記録に失敗理由を残す）。
3. **`resolve.go` 実装（グリーン）**: 定数・エラー・`Target`・`Resolve`・`hasExcludedSegment`。`resolve_test.go` のみ先にグリーンにする（`--skip-frontend` 実行。`list`/`handler` はまだ失敗のまま）。
4. **`list.go` 実装（グリーン）**: `FileEntry`・`ListResult`・`List`・`maxListEntries`。
5. **`handler.go` 実装（グリーン）**: `NewHandler`・`FileResponse`・`statusFor`。
6. **`workspaces.Store.Contains` 実装（グリーン）**。
7. **配線**: `main.go`（`wsStore` 共有、`markdown.NewHandler(wsStore.Contains)`、2 ルート登録）。`scripts/process/build.sh --skip-frontend` が全グリーン。
8. **統合テスト（レッド→グリーン）**: `tests/integration/web/web_markdown_test.go` の `TestWebMarkdownGetAndList` / `TestWebMarkdownRejects` を書き、`build.sh --skip-frontend && integration_test.sh --categories "web" --specify "WebMarkdownGetAndList|WebMarkdownRejects"` を実行。実装前は 404（ルート無し）で失敗することを先に確認しておく（Step 7 の前に一度実行してレッドを記録してよい）。配線後にグリーン。

### Phase B: SPA（フロントエンド、単体テスト先行）

9. **依存追加（§3）**: `npm --prefix features/web/web install --save react-markdown@^10.1.0 remark-gfm@^4.0.1 mermaid@^12.4.1`、`vite.config.ts` の `chunkSizeWarningLimit`。`package-lock.json` をコミット対象に含める。
10. **SPA 単体テスト（レッド）**: `markdownUrl.test.ts`、`markdownPaths.test.ts`、`api/markdown.test.ts`、`MermaidBlock.test.tsx`、`MarkdownRenderer.test.tsx`、`MarkdownViewer.test.tsx`、`MdFileList.test.tsx`、`ChatView.test.tsx` の追加分、`launchParams.test.ts` の変更分、`App.test.tsx` の追加分を書く。`scripts/process/build.sh` を実行し、「モジュール／機能が無い」ことによる失敗を確認（想定外の理由—環境不調・テストコードの誤り—なら直す）。
11. **末端から実装（グリーン）**: `markdownUrl.ts` → `markdownPaths.ts` → `api/markdown.ts` → `MermaidBlock.tsx` → `MarkdownRenderer.tsx` → `MarkdownViewer.tsx` → `MdFileList.tsx` → `MessageBody.tsx`・`ChatView.tsx` → `launchParams.ts` → `MarkdownOverlay.tsx`・`App.tsx` → `styles.css`。各段で `build.sh` を回し、該当テストがグリーンになることを確認（フロント単体は `build.sh` 経由のみ）。
12. **後始末**: 未使用の import／変数を削除（YAGNI）。`App.tsx` 増分が最小であることを確認。

### Phase C: ビルド分離・統合・ドキュメント

13. **バンドル分離の統合テスト**: `build.sh`（フラグ無し）後に `dist/assets` を確認し、Mermaid の識別文字列を決めて `TestWebMarkdownBundleSplit` を書き、グリーンにする（Step 8 で書いたテストに追記）。
14. **目視スモーク（補助。User Review 2）**: `bin/web` を起動し、実ブラウザで Mermaid（`flowchart LR; A-->B`）が SVG で描画されること、壊れた構文でエラー枠＋他本文が表示されること、ダーク/ライトで読めることを 1 回確認し、結果を総合判定に記載。
15. **ドキュメント更新**（§Documentation）。
16. **最終 Verification Plan を実行**し、**総合判定（testing-rules §9）** を本計画書に追記する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests（Go ＋ フロント typecheck/vitest/vite build）**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   **Log Verification**: `internal/markdown`（`TestResolve`・`TestList_*`・handler 各ケース）、`internal/workspaces`（`TestStore_Contains`）の PASS。vitest の `markdownUrl`・`markdownPaths`・`api/markdown`・`MermaidBlock`・`MarkdownRenderer`・`MarkdownViewer`・`MdFileList`・`ChatView`・`launchParams`・`App` が PASS し、既存テストに失敗・スキップが無い。`vite build` が成功し、`dist/assets` に Mermaid 用の別チャンクが出力される。ログに `act(...)` 警告・`Warning:` が出ていない。

2. **Integration Tests（Markdown API・バンドル分離）**:
   ```bash
   ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "web" --specify "WebMarkdown"
   ```
   *   **Log Verification**: `TestWebMarkdownGetAndList`・`TestWebMarkdownRejects`・`TestWebMarkdownBundleSplit` が PASS。`Rejects` の各行が期待ステータス（401/400/403/404/413/405）で、応答本文に外部ファイルの中身・絶対パスが含まれない。`bin/web` のログにファイル本文が出ていない。

3. **Integration Tests（Web 既存機能の回帰）**:
   ```bash
   ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "web" --specify "WebSkills|WebWorkspaces|WebChat|WebOpenFollow"
   ```
   *   **Log Verification**: すべて PASS（`workspaces` の `wsStore` 共有化・`launchParams` の変更による回帰が無い）。

4. **Integration Tests（Slack/Push の回帰・任意）**:
   ```bash
   ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "web" --specify "WebSlack|WebPush"
   ```

5. **E2E Tests**: **新規 E2E は追加しない。** 理由: `tests/e2e/` は placeholder で E2E 基盤（Playwright 等）が未導入であり、導入は別仕様の範囲（User Review 1）。画面の挙動は `App.test.tsx` 等の vitest（検証シナリオ 1〜5 に 1 対 1 対応）と、API の実プロセス統合テストで自動検証する。Mermaid の実ブラウザ描画のみ Step 14 の補助的な目視確認とする。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序
1. `Resolve`（パス安全性）→ `List` → `handler`（Go 単体）→ `Store.Contains`
2. 実プロセス `bin/web` + Guard + 実ファイルシステム（Go 統合）→ バンドル分離
3. `markdownUrl` / `markdownPaths`（純粋関数）→ `api/markdown` → `MermaidBlock` → `MarkdownRenderer`
4. `MarkdownViewer` / `MdFileList` → `ChatView`（リンク化）→ `launchParams` → `App`（入口 3 種・状態維持）

#### 観点チェックリスト
| # | 観点 | 本計画 |
|---|------|--------|
| 1 | 正常系 | 一覧／本文取得、GFM 描画、Mermaid 描画（モック）、3 入口から開く |
| 2 | 異常系・境界値 | 空／絶対／`..`／NUL／非 md／除外ディレクトリ／2 MiB ちょうどと +1／未登録／未認証／メソッド違い／Mermaid 構文エラー／401 |
| 3 | 外部連携 | 実 `bin/web` + 実 FS + 実 Cookie 認証（統合）、実 symlink による脱出試験 |
| 4 | データ一貫性 | `content` がディスクの本文と完全一致、`textContent` が元文と一致（リンク化は表示のみ）、`join(segments)==content` |
| 5 | 状態遷移 | 一覧→ファイル→戻る／閉じる、Escape、ビューア開閉後も `ChatView` の入力・履歴が維持 |
| 6 | 設定・構成の反映 | `urlTransform`/`components` の差し替えが効いている（`javascript:` が `a` にならない）、`securityLevel: "strict"` で `initialize` |
| 7 | 副作用 | symlink を辿らない一覧、`Cache-Control: no-store`、ログに本文なし、Mermaid の一時 DOM の除去、アンマウント後の state 更新なし |

#### セルフレビュー結果（§8.4）
1. **網羅性**: REQ-M1〜M8 と検証シナリオ 1〜7 を、Go 単体／Go 統合／vitest の少なくとも 1 つで自動検証。Mermaid の実描画のみ jsdom の制約で目視補助（総合判定で ⚠️ になり得ることを明記）。
2. **証拠の十分性**: API は「200 が返る」ではなく本文の完全一致・並び順・除外・ステータス別本文を断言。XSS は「要素が生成されない」と「テキストとして見える」の両方を断言。
3. **迂回排除**: 一覧／本文ともサーバ側の同一 `Resolve`/除外ロジックを通る（ハンドラ試験で `Resolve` 経由を確認）。symlink は実ファイルで作成し、`EvalSymlinks` 後の検査が効いていることを `symlink_to_git`/`symlink_to_txt` で確認。UI は `ReactMarkdown` の `components` が実際に使われること（`pre` に包まれない Mermaid、`span.md-link-disabled`）で確認。
4. **依存関係**: `Resolve` → `List`/`handler` → 統合、`markdownUrl`/`MermaidBlock` → `MarkdownRenderer` → `MarkdownViewer` → `App` の順で積み上げ、下位がグリーンでない限り上位の PASS に意味が無い構造を守る。

### 総合判定プロセス（testing-rules §9）

実装完了後、上記コマンドの全結果を踏まえ、本節に **総合判定結果**（スキップ／部分エラー／迂回／カバレッジ／外部状態、および Mermaid 実描画の目視結果）を追記する。判定は機械的に ✅ としない。

### 総合判定結果

**判定**: ⚠️ 条件付き確認完了（Mermaid の実ブラウザ描画は 2026-12-15 に利用者が実機で確認済み。残る条件は、既存の `TestRestartRootApps` の環境依存と、有界読み取りの試験が無いことの 2 点で、仕様 005 で扱う）

#### レッド記録（TDD）
| 対象 | 先に書いた試験 | 失敗の理由（実装前） |
|------|----------------|----------------------|
| Go `internal/markdown`・`Store.Contains` | `resolve_test.go` / `list_test.go` / `handler_test.go` / `TestStore_Contains` | `undefined: List` / `ListResult` / `NewHandler` / `FileResponse`（機能がまだ無い。コンパイルで失敗） |
| SPA 一式 | `markdownUrl` / `markdownPaths` / `api/markdown` / `MermaidBlock` / `MarkdownRenderer` / `MarkdownViewer` / `MdFileList` / `ChatView` 追加分 / `launchParams` / `App` 追加分 | `Cannot find module './markdown'` 等 TS2307、`onOpenMarkdown` が `ChatViewProps` に無い（機能がまだ無い。typecheck で失敗） |
| 統合 `TestWebMarkdown*` | — | **レッドを実装前に取っていない**（Go 実装を先に配線したため）。統合の代わりに、同じ振る舞いを Go 単体のレッドで先に固定している |

#### テスト結果サマリ
- `./scripts/process/build.sh` PASS（Go 単体: `internal/markdown`・`internal/workspaces` を含む全 PASS、vitest 20 ファイル / 176 件 PASS、`vite build` 成功。Mermaid は `mermaid.core-*.js` ほか別チャンクに分離）
- `integration_test.sh --categories "web" --specify "WebMarkdown|WebSkills|WebWorkspaces|WebChat|WebOpenFollow|WebSlack|WebPush"` PASS（`TestWebMarkdownGetAndList`・`TestWebMarkdownRejects`・`TestWebMarkdownBundleSplit` を含む 14 件）
- `integration_test.sh --categories "repo,web"` は **`repo` の `TestRestartRootApps` が FAIL**（`web` は全 PASS）。本変更とは無関係の既存の環境依存（後述）
- 事実上スキップ: 0 件（`t.Skip` なし）

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | なし |
| 2 | 部分的なエラー | ⚠️ | vitest ログの `not wrapped in act(...)` は既存 App テストにも出る既存の警告。本計画で足した「list button disabled」テストは `act` で包んで解消。bin/web ログにファイル本文・絶対パスは出ていない |
| 3 | 迂回処理による偽成功 | ✅ | 統合は実 `bin/web`・実ファイルシステム・実 symlink・Cookie 認証を通る。`pre` に包まれない Mermaid、`span.md-link-disabled` など `components` の差し替えが効いていることを DOM で確認 |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | `securityLevel: "strict"`・`theme` を `initialize` の引数で断言。バンドル分離は実ビルド成果物の中身（`mermaidAPI`）で確認 |
| 5 | テスト間の依存・順序 | ✅ | `--specify "WebMarkdown"` 単独でも PASS（Step 8・13 で単独実行） |
| 6 | カバレッジの妥当性 | ⚠️ | REQ-M1〜M8 と検証シナリオ 1〜7 を自動検証。ただし (a) Mermaid の実描画（シナリオ 2）は jsdom ではモックのみ（実描画は利用者が実機で確認済み。下の追記を参照）、(b) 読み取り中にファイルが肥大化した場合の有界読み取りは単体では未検証（計画から削除した試験） |
| 7 | 外部システムの状態 | ⚠️ | 本ホストには LaunchAgent（`pab.agentd` / `pab.web`）が導入されており、`repo` の `TestRestartRootApps` は `ROOT` を無視して実プロセスを `launchctl kickstart` する。そのため `starts_with_stubs`/`start_failure` が FAIL し、実行の副作用として稼働中の agentd/web が再起動された（新バイナリで稼働）。本変更の差分ではなく既存スクリプトとホスト構成の相性 |

#### 判定理由
サーバ側の安全性（トラバーサル・symlink 脱出・除外・サイズ上限・未登録・未認証・メソッド）と、SPA の描画・サニタイズ・入口 3 種・チャット状態の維持は、Go 単体／実プロセス統合／vitest で自動証拠を取った。実装完了時点では、ビルド成果物の Mermaid が実ブラウザで SVG として描画されること（検証シナリオ 2、Step 14）は、この環境に Chromium 系ブラウザが無く自動化も目視もできておらず、jsdom では `getBBox` 等が無いためモックでの検証に留まっていた。`TestRestartRootApps` の ROOT 無視（LaunchAgent 導入ホストで落ちる）は別件として切り出す。

#### 追記（2026-12-15・確かめ後の更新）
- **Mermaid の実描画**: 利用者が実機のブラウザで、Mermaid が図として描画されることを確認した（検証シナリオ 2 / Step 14 の目視確認が取れた）。これにより、判定の条件のうち「Mermaid の実ブラウザ描画が未確認」は解消した。E2E 基盤の別仕様化は引き続き推奨する（自動の回帰としては未整備）。
- **自分で再確認した結果**: `build.sh`（vitest 20 ファイル / 176 件）と、`integration_test.sh --categories "web" --specify "WebMarkdown|WebSkills|WebWorkspaces|WebChat|WebOpenFollow"` が通ることを再確認した。変異（ルート外判定の削除、実体パスでの再検査の削除、サイズ上限のずらし、URL 変換の素通し）で試験が落ちることも確認した。一方、`io.LimitReader` を外しても全試験が通る（変異が生き残る）ことを確認した。
- **残る条件**: 上の 2 点（`TestRestartRootApps` の環境依存、有界読み取りの試験不足）。いずれも仕様 005-HermeticTestsAndBoundedRead で扱う。

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/main/ideas/004-WebMarkdownViewer.md`
*   **更新内容**:
    - §4 検証シナリオ 5 のカッコ書き「（未ログインならログイン後に遷移）」を削除し、「ログイン済みの状態で開く。未ログイン時は既存どおりログイン後に `/` へ戻る（クエリは保持しない。保持が必要なら別仕様）」に修正（User Review 5）。
    - REQ-M4 の画像の扱いを「画像は読み込まず `[画像: alt]` のプレースホルダで表示」に具体化（User Review 3）。
    - REQ-M6 のリンクを「`http`/`https` のみ実リンク。相対・`#` は文字表示」と具体化（User Review 4）。
    - §3 実現方針 1 に API の応答形式（JSON `{path, content, size, mod_time}`）を追記（User Review 6）。

#### [MODIFY] `README.md`
*   **更新内容**: `## ワークスペース` 節の近くに「Markdown ビューア」の短い説明（メニュー「Markdown 一覧」、チャット内 md パスのリンク、`/?work_dir=<abs>&md=<relative>`、対象は登録ワークスペース配下の `.md` のみ・読み取り専用、Mermaid 対応、生 HTML 非描画）を追加。`## 関連リンク` に本仕様 [004-WebMarkdownViewer.md](prompts/phases/000-foundation/branches/main/ideas/004-WebMarkdownViewer.md) を追記。

#### （far-knowledge）
*   実装コミット後、`.cursor/rules/far-knowledge-memory.mdc` に従い `record-far-knowledge` を実施する（新規パッケージ `internal/markdown`、新 API 2 本、md ビューアの安全方針＝生 HTML 無効・Mermaid strict・symlink 脱出禁止、を記録候補とする）。本計画の作成時点では実施しない。
