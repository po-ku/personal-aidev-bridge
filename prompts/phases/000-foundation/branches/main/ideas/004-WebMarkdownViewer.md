# 004: 作成した Markdown を Web から参照する（Markdown / Mermaid レンダリング）

> **関連**: far-knowledge `web-spa-api`（SPA 認証・skills API・deep-link）、`security-boundary`（Tailscale + 共有トークン）、`workspace-isolation`（ワークスペース単位の分離）
> **現状コード**: `features/web/main.go`（ルーティング・`auth.Guard`）、`features/web/internal/skills/`（ワークスペース内ファイル列挙 API の先例）、`features/web/internal/workspaces/`（登録ワークスペース）、`features/web/web/src/components/ChatView.tsx`（メッセージはプレーンテキスト表示）

## 1. 背景 (Background)

エージェントはワークスペース内に仕様書・実装計画・調査レポートなどの Markdown（`.md`）を作成する。しかし Web UI からは、チャットに出たパス文字列を読むことしかできず、**ファイルの中身を Web 上で確認する手段が無い**。モバイル（Tailscale 経由の PWA）で作業する場面では、成果物を確認するために PC のエディタへ戻る必要がある。

また、これらの md には見出し・表・コードブロックに加え **Mermaid 図**（```` ```mermaid ````）が多用される。ソースのままテキストで見せても読めないため、**HTML としてレンダリング**し、**Mermaid は図として描画**したい。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-M1: Markdown 取得 API**
  - `GET /api/web/markdown?work_dir=<abs>&path=<workspace-relative>` で md の本文（生テキスト）を返す。応答は JSON `{path, content, size, mod_time}` で、`content` が生テキスト。`auth.Guard` 配下に置く。
  - 拡張子は `.md` のみ許可。それ以外は 400。存在しなければ 404。
  - `work_dir` は **登録済みワークスペース**でなければならない（未登録は 403/400）。
  - レスポンスのサイズ上限（例: 2 MiB）を設け、超過は 413。

- **REQ-M2: 閲覧範囲の制限（パストラバーサル防止）**
  - `path` は `work_dir` 起点の相対パスのみ。絶対パス・`..` によるルート外参照・**symlink によるルート外への脱出**を拒否する（パス正規化と実体解決の後に `work_dir` 配下であることを検証）。
  - 閲覧対象は `work_dir` 配下の `.md` のみ。`.git/` と `node_modules/` 配下は対象外。 — `backlog:e5c54bb8-4151-4539-9d88-54a13a2ae719`（仮の決定）

- **REQ-M3: Markdown 一覧 API**
  - `GET /api/web/markdown/files?work_dir=<abs>` で、`work_dir` 配下の `.md` を相対パス・更新時刻付きで返す（更新時刻の新しい順）。
  - REQ-M2 の除外・登録済み検証を共有する。

- **REQ-M4: Markdown のレンダリング表示（text ではなく render）**
  - SPA に Markdown ビューア画面を追加し、見出し・段落・リスト・表・引用・インラインコード・コードブロック・リンク・画像を HTML として表示する（画像は読み込まず、`[画像: alt]` のプレースホルダで表示する）。
  - GFM（表、タスクリスト、取り消し線）に対応する。
  - ソース表示（生テキスト）への切り替えを用意する（任意の確認用）。

- **REQ-M5: Mermaid のレンダリング**
  - ```` ```mermaid ```` コードブロックを図（SVG）として描画する。
  - 構文エラー時は図の代わりにエラー表示とソースを出し、ページ全体の描画は壊さない。
  - ダーク／ライトなど現行テーマで読める配色にする。

- **REQ-M6: 安全なレンダリング**
  - md 内の **生 HTML は描画しない**（無効化してテキストとして扱う）。Mermaid は `securityLevel: "strict"` で描画する。リンクは `http` / `https` のみ実リンク（`target="_blank" rel="noopener noreferrer"`）とし、相対・`#` は文字として表示、`javascript:` 等は拒否する。 — `backlog:56de374b-3bde-4467-99d7-b33a7a72555f`（仮の決定）
  - エージェントが生成した md が共有トークン配下の API を勝手に叩けないこと（XSS 無効化）を目的とする。

- **REQ-M7: 入口（SPA から開く導線）**
  - (a) 選択中ワークスペースの **md 一覧**から選んで開ける。
  - (b) チャット内のアシスタント本文に出る md のワークスペース相対パス（例: `prompts/phases/.../004-Foo.md`）を **リンク化**し、タップでビューアが開く。
  - (c) deep-link: `/?work_dir=<abs>&md=<relative>` で直接ビューアを開ける（既存の launch params と整合させる）。
  - ビューアを閉じるとチャット状態（セッション・ストリーム）を壊さずに戻れる（`ChatView` を再マウントしない）。

- **REQ-M8: ライブラリは同梱**
  - Markdown / Mermaid のレンダリングライブラリは npm 依存としてビルドに同梱し、**CDN など外部ネットワークに依存しない**（Tailscale 閉域でも動く）。 — `backlog:3a670297-7362-46db-8937-e4e1f64f8027`（仮の決定）
  - Mermaid は**ビューア表示時のみ動的 import（遅延ロード）**し、チャット画面の初期ロードサイズを増やさない。

### 2.2 任意要件 (Nice to Have)

- **REQ-MO1: 目次（見出しアウトライン）**と、アンカーリンク（`#heading`）によるページ内ジャンプ。
- **REQ-MO2: 自動更新**。エージェントが md を更新したとき、再読込ボタンまたは一定間隔のポーリングで反映。
- **REQ-MO3: md 内の相対リンク**（他の `.md` へのリンク）をビューア内遷移として扱う。
- **REQ-MO4: コードブロックのシンタックスハイライト**。
- **REQ-MO5: md 内の相対画像**の配信（画像ファイル用 API が必要。本仕様では対象外とし、別仕様で検討）。

### 2.3 制約・対象外

- **`.md` 以外のファイル**（コード、画像、PDF 等）の閲覧は対象外（ユーザー指定: md に限る）。
- md の **編集・保存・削除**は対象外（読み取り専用）。
- `agentd` は変更しない。ファイルアクセスは `features/web` 内で完結させ、`agentd` の loopback 限定の境界を維持する。
- 認証・ネットワーク境界は既存（共有トークン + Tailscale）を踏襲し、新たな認証方式は導入しない。
- feature 間 import を増やさない。共通化が必要なら `shared/libs/go/` に置く。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
flowchart LR
  subgraph SPA["features/web/web (React SPA)"]
    List["MdFileList"]
    Chat["ChatView\n(md パスをリンク化)"]
    Viewer["MarkdownViewer"]
    MD["Markdown renderer\n(GFM, raw HTML off)"]
    MM["MermaidBlock\n(dynamic import)"]
    List --> Viewer
    Chat --> Viewer
    Viewer --> MD --> MM
  end
  subgraph Web["features/web (Go)"]
    Guard["auth.Guard"]
    API["internal/markdown\nGET /api/web/markdown\nGET /api/web/markdown/files"]
    WS["internal/workspaces\n(登録検証)"]
    Guard --> API --> WS
  end
  Viewer -- "fetch" --> Guard
  List -- "fetch" --> Guard
```

1. **Go: `features/web/internal/markdown`（新規パッケージ）**
   - `Resolve(workDir, rel) (absPath, error)`: `filepath.Clean` → `workDir` と結合 → `filepath.EvalSymlinks` → `workDir` の実体配下であることを検証。`.md` 拡張子・除外ディレクトリ・サイズ上限もここで検査する。
   - `List(workDir)`: `filepath.WalkDir` で `.md` を列挙（`.git`・`node_modules` はスキップ、symlink ディレクトリは辿らない）。件数上限を設ける。
   - `NewHandler(registry)`: `/api/web/markdown` と `/api/web/markdown/files` を提供。登録ワークスペース照会は `internal/workspaces` の Store を注入。
2. **配線**: `features/web/main.go` で `mux.Handle("/api/web/markdown", guard.Middleware(...))` および `/api/web/markdown/files` を追加（`skills` と同様）。SPA の catch-all より前に登録。
3. **SPA**
   - `src/api/markdown.ts`: `getMarkdown(workDir, path)` / `listMarkdownFiles(workDir)`（`apiRequest` 利用）。
   - `src/components/MarkdownViewer.tsx`: 取得・ローディング・エラー・ソース/表示切替。
   - `src/components/MermaidBlock.tsx`: `import("mermaid")` を動的に行い `securityLevel: "strict"` で SVG 化、エラー時はフォールバック。
   - `src/components/MdFileList.tsx`: 一覧とフィルタ。
   - `ChatView`: アシスタント本文中の `*.md` 相対パスをリンク化（表示のみの変換。SSE / `ToolBlock` の形は変更しない）。
   - `launchParams.ts`: `md` クエリを追加。
   - Markdown レンダラは生 HTML を描画しない構成の npm ライブラリ（例: `react-markdown` + `remark-gfm`。選定は実装計画で確定）を使用。
4. **セキュリティ**: Guard 配下のみ。サーバーで REQ-M2 を強制し、クライアントは REQ-M6 を強制する（二重の防御）。ログにファイル本文を出さない。
5. **ドキュメント**: `settings/example/web.yaml` に設定追加は不要（上限値は定数。必要になれば別途キー化）。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **一覧から開いて render される**
   1. ワークスペース内に `docs/sample.md`（見出し・表・コードブロック・リスト）を置く。
   2. Web にログインし、そのワークスペースを選択して「Markdown 一覧」を開く。
   3. `docs/sample.md` が一覧に出る。選ぶとビューアが開き、見出しが `<h1>`、表が `<table>` として表示され、生の `#` や `|---|` が見えない。
2. **Mermaid が図として描画される**
   1. 次の内容の md を置く。
      ```` ```mermaid ````
      `flowchart LR; A-->B`
      ```` ``` ````
   2. ビューアで開くと、コードのテキストではなく SVG の図（ノード A, B と矢印）が表示される。
3. **Mermaid の構文エラー**
   1. 壊れた mermaid ブロックを含む md を開く。
   2. 該当箇所にエラー表示とソースが出て、同じ md の他の見出し・本文は通常どおり表示される。
4. **チャットからの導線**
   1. エージェントが応答で `docs/sample.md` に言及する（応答本文にパスが含まれる）。
   2. そのパスがリンクとして表示され、タップするとビューアが開く。
   3. ビューアを閉じるとチャット（進行中のストリーム含む）が維持されている。
5. **deep-link**
   1. `/?work_dir=<abs>&md=docs/sample.md` を開くとビューアが直接表示される（ログイン済みの場合。未ログイン時は既存どおりログイン後に `/` へ戻り、クエリは保持しない。保持が必要なら別仕様）。
6. **セキュリティ**
   1. `path=../../etc/passwd`、絶対パス、`work_dir` 外へ向く symlink、`.md` 以外（`.go` / `.png`）、`.git/` 配下を指定すると、いずれも 4xx で内容が返らない。
   2. 未登録の `work_dir` では 4xx。トークン無し（未ログイン）では 401/リダイレクト。
   3. md に `<script>alert(1)</script>`、`<img src=x onerror=...>`、`[x](javascript:alert(1))` を入れても、スクリプトは実行されず、リンクは無効化される。
7. **回帰**: 既存のチャット送受信・SSE follow・skills API・Push はこの機能追加後も従来どおり動く。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
|------|----------|
| REQ-M1 | Go 単体: `internal/markdown` handler（正常/404/400/413/未登録ワークスペース） |
| REQ-M2 | Go 単体: `Resolve` のトラバーサル（`..`・絶対パス・symlink 脱出・`.git`・`node_modules`・非 `.md`） |
| REQ-M3 | Go 単体: `List` の除外・並び順・件数上限 |
| REQ-M1/M2/M3 | 統合: `bin/web` を起動し、Guard 配下で API の正常・異常系を HTTP で検証（トークン無し 401 を含む） |
| REQ-M4 | フロント単体（vitest）: `MarkdownViewer` が見出し/表/リストを DOM 要素として描画、ソース切替 |
| REQ-M5 | フロント単体: `MermaidBlock` が SVG を出力（mermaid はモックまたは jsdom 対応方法を実装計画で固定）／構文エラー時のフォールバック |
| REQ-M6 | フロント単体: `<script>`・`onerror`・`javascript:` を含む md を描画しても要素が生成されない／リンクが無効化される |
| REQ-M7 | フロント単体: `ChatView` の md パスリンク化、`launchParams` の `md`、`App` でのビューア開閉後にチャット状態が維持されること |
| REQ-M8 | ビルド検証: `scripts/process/build.sh` の成功、`dist` に mermaid が別チャンクで出力されること（初期バンドルに含まれない） |

### ビルド・全体検証

1. ビルド＋単体テスト（Go / フロントの typecheck・vitest・vite build を含む）:
   `scripts/process/build.sh`

2. Web の Markdown API 統合テスト（新規 `tests/integration/web/web_markdown_test.go`）:
   `scripts/process/integration_test.sh --categories "web" --specify "WebMarkdown"`

3. Web 既存機能の回帰確認（スキル API・ワークスペース・チャット・open-follow）:
   `scripts/process/integration_test.sh --categories "web" --specify "WebSkills|WebWorkspaces|WebChat|WebOpenFollow"`

> `agentd` / `repo` カテゴリは影響しないため実行対象に含めない。

---

## 6. 仮の決定・確認事項

- **仮の決定**: 閲覧範囲は登録ワークスペース配下の `.md` のみ（`.git`・`node_modules` 除外、symlink 脱出禁止）。 — `backlog:e5c54bb8-4151-4539-9d88-54a13a2ae719`
- **仮の決定**: ライブラリは CDN を使わず同梱し、Mermaid は動的 import で遅延ロード。 — `backlog:3a670297-7362-46db-8937-e4e1f64f8027`
- **仮の決定**: md 内の生 HTML は無効化し、Mermaid は `securityLevel: "strict"`、リンクは http/https/相対のみ。 — `backlog:56de374b-3bde-4467-99d7-b33a7a72555f`
