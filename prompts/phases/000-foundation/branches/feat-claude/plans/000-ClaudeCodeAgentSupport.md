# 000-ClaudeCodeAgentSupport

> **Source Specification**: [000-ClaudeCodeAgentSupport.md](../ideas/000-ClaudeCodeAgentSupport.md)  
> **仮決定（維持）**: 既定 agent は `cursor` — `backlog:5164e6b4-395d-417b-9aae-a8b14da5e617`  
> **仮決定（維持）**: 一覧ラベルにレジストリ名の `agent_name` を含める — `backlog:ced60de4-b2b5-4d8d-9759-34f220cacc64`  
> **本計画対象外**: REQ-C7（前回 agent の localStorage 記憶）、Codex 有効化、Claude アダプタ再実装、Playwright E2E 基盤導入、モデル選択 UI

## Goal Description

arctic-tern 組み込みの `claudecode` アダプタを `agentd` で blank import して登録可能にし、SPA から `GET /api/v1/agents` で一覧取得・新規セッション時に agent 選択できるようにする。セッション一覧ラベルに `agent_name` を含め、README に Claude Code CLI を任意前提として追記する。

## User Review Required

None.（仕様の仮決定 2 件は現状案どおり本計画に織り込み。表示名マッピング REQ-C6 は本計画に含める。REQ-C7 は含めない。）

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| REQ-C1: `claudecode` blank import・CLI 不在スキップ・アダプタ非複製 | Proposed Changes > `features/agentd/main.go` + `tests/integration/agentd/agentd_claudecode_test.go` |
| REQ-C2: `GET /api/v1/agents` を SPA が利用・失敗時 `["cursor"]` | Proposed Changes > `features/web/web/src/api/agents.ts` (+ test) + App 配線 + web 統合 |
| REQ-C3: NewSessionForm で agent 選択・既定 `cursor`・createSession に渡す | Proposed Changes > `NewSessionForm` / `sessions.ts` / `App.tsx` (+ tests) |
| REQ-C4: 一覧ラベルに `agent_name` | Proposed Changes > `sessionListLabel.ts` (+ test) + App |
| REQ-C5: README 任意前提に Claude Code | Documentation > `README.md` |
| REQ-C6: 表示名マッピング（任意） | Proposed Changes > `agentDisplayName`（送信値はレジストリ名） |
| REQ-C7: 前回選択記憶 | **本計画では実装しない**（仕様 Nice to Have・必須外） |
| 検証シナリオ 1〜7 | Verification Plan（agentd/web 統合 + Vitest）。シナリオ 5 の実 CLI ターンは CI では登録経路で代替 |
| 非要件: アダプタ複製・Codex・sandbox 再写し・モデル UI | 扱わない |

## Proposed Changes

依存関係順・**テスト先行（TDD）**。各層で `_test` / `*.test.ts(x)` を本番変更より先に書き、レッド→グリーン。

### 1. セッション一覧ラベル（REQ-C4）

#### [MODIFY] [sessionListLabel.test.ts](features/web/web/src/sessionListLabel.test.ts)

*   **Description**: ラベルに `agent_name` を含める契約へ更新する（実装より先にレッド）。
*   **ケース（更新／追加）**:
    1. `formatSessionListLabel({ id: "a1b2cdef-xxxx", agent_name: "claudecode", sandbox_mode: "workspace-write", status: "active" }, 1)`  
       → `"1. a1b2 (claudecode / workspace-write / active)"`
    2. `agent_name` 欠落または空白 → `"1. a1b2 (unknown / workspace-write / active)"`
    3. 既存の `sandbox_mode` 欠落ケースは `agent_name: "cursor"` を付けて  
       `"1. a1b2 (cursor / unknown / active)"` に更新
    4. `sortSessionsForList` 既存ケースは維持（`agent_name` フィールドを付与するだけ）

#### [MODIFY] [sessionListLabel.ts](features/web/web/src/sessionListLabel.ts)

*   **Technical Design**:
    ```ts
    export function formatSessionListLabel(
      sess: Pick<SessionInfo, "id" | "status" | "sandbox_mode" | "agent_name">,
      ordinal: number,
    ): string {
      const agent = sess.agent_name?.trim() || "unknown";
      const mode = sess.sandbox_mode?.trim() || "unknown";
      return `${ordinal}. ${shortSessionId(sess.id)} (${agent} / ${mode} / ${sess.status})`;
    }
    ```
*   **Logic**:
    1. 表示順は `追番. 短縮ID (agent / sandbox / status)`。
    2. `agent_name` / `sandbox_mode` いずれも trim 後空なら `unknown`。
    3. 破棄ボタンの `aria-label`（フル ID）は変更しない。

---

### 2. agent 表示名（REQ-C6）

#### [NEW] [agentDisplayName.test.ts](features/web/web/src/agentDisplayName.test.ts)

*   **ケース**:
    1. `agentDisplayName("claudecode")` → `"Claude Code"`
    2. `agentDisplayName("cursor")` → `"Cursor"`
    3. 未知名 `"other"` → `"other"`（そのまま）

#### [NEW] [agentDisplayName.ts](features/web/web/src/agentDisplayName.ts)

*   **Technical Design**:
    ```ts
    export function agentDisplayName(name: string): string {
      switch (name) {
        case "claudecode":
          return "Claude Code";
        case "cursor":
          return "Cursor";
        default:
          return name;
      }
    }
    ```
*   **Logic**: UI ラベル専用。`POST /api/v1/sessions` の `agent` 値には使わない。

---

### 3. `listAgents` API クライアント（REQ-C2）

#### [NEW] [agents.test.ts](features/web/web/src/api/agents.test.ts)

*   **ケース**:
    1. `GET /api/v1/agents` が  
       `[{"name":"cursor","supports_interrupt_resume":false},{"name":"claudecode","supports_interrupt_resume":false}]`  
       を返すとき、`listAgents()` は `["cursor","claudecode"]` を返す
    2. 空配列 `[]` → `[]`（呼び出し側がフォールバックする／または `listAgents` 内で `["cursor"]` — **本計画では `listAgents` は生の名前配列を返し、空／失敗時フォールバックは `App` 側で `["cursor"]`**）
    3. HTTP 500 → throw `ApiError`（フォールバックは App）
    4. 要素に `name` が無い／空は結果から落とす

#### [NEW] [agents.ts](features/web/web/src/api/agents.ts)

*   **Technical Design**:
    ```ts
    import { apiRequest } from "./client";

    export type AgentInfo = {
      name: string;
      supports_interrupt_resume?: boolean;
    };

    // listAgents returns registered coding-agent names from CAWA GET /api/v1/agents.
    export async function listAgents(): Promise<string[]> {
      const data = await apiRequest<AgentInfo[]>("/api/v1/agents");
      return data
        .map((a) => a.name?.trim() ?? "")
        .filter((n) => n.length > 0);
    }
    ```
*   **Logic**:
    1. 応答は arctic-tern 契約どおり **JSON 配列**（`{ agents: [...] }` ラッパは扱わない）。
    2. 追加のサーバ API は作らない（既存 front proxy 経由）。

#### [MODIFY] [sessions.test.ts](features/web/web/src/api/sessions.test.ts)

*   **追加ケース**: `createSession("/ws-a", { agent: "claudecode", sandboxMode: "workspace-write" })` の body が  
    `{ agent: "claudecode", work_dir: "/ws-a", sandbox_mode: "workspace-write" }`。
*   **維持**: `agent` 省略時は `"cursor"`。

#### [MODIFY] [sessions.ts](features/web/web/src/api/sessions.ts)

*   **Logic**: 既存の `params?.agent ?? "cursor"` を維持。UI から明示 `agent` を渡せることを試験で固定するだけ（本番ロジック変更は不要な場合あり）。

---

### 4. NewSessionForm（REQ-C3 / REQ-C6）

#### [MODIFY] [NewSessionForm.test.tsx](features/web/web/src/components/NewSessionForm.test.tsx)

*   **Description**: agent 選択と submit 引数を固定する（実装前にレッド）。
*   **ケース**:
    1. `agents={["cursor","claudecode"]}` のとき `data-testid="agent-select"` が存在し、初期値は `"cursor"`。option の表示テキストに `Cursor` / `Claude Code` が含まれる（`agentDisplayName`）。
    2. agent を `claudecode`、sandbox を `workspace-write` のまま submit → `onCreate` が `("workspace-write", "claudecode")` で呼ばれる。
    3. `agents={["claudecode"]}` のみ（cursor 無し）→ 初期選択は `"claudecode"`（配列先頭）。
    4. `agents={["cursor"]}` のみ → agent select は出してもよいが選択肢は cursor のみ。submit は `("workspace-write", "cursor")`。
    5. `disabled={true}` のとき agent / sandbox / ボタンが disabled。

#### [MODIFY] [NewSessionForm.tsx](features/web/web/src/components/NewSessionForm.tsx)

*   **Technical Design**:
    ```tsx
    import { agentDisplayName } from "../agentDisplayName";
    import { SandboxMode } from "../api/sessions";

    export type NewSessionFormProps = {
      disabled: boolean;
      agents: string[];
      onCreate: (sandboxMode: SandboxMode, agent: string) => void;
    };

    export function NewSessionForm({ disabled, agents, onCreate }: NewSessionFormProps) {
      const defaultAgent = agents.includes("cursor") ? "cursor" : (agents[0] ?? "cursor");
      const [sandboxMode, setSandboxMode] = useState<SandboxMode>("workspace-write");
      const [agent, setAgent] = useState(defaultAgent);
      // agents が後から変わったとき: cursor 優先で選択を補正（未選択名が消えたら defaultAgent へ）
      // ...
      function handleSubmit(e: FormEvent) {
        e.preventDefault();
        onCreate(sandboxMode, agent);
      }
      return (
        <form onSubmit={handleSubmit}>
          <label>
            エージェント
            <select data-testid="agent-select" value={agent} disabled={disabled}
              onChange={(e) => setAgent(e.target.value)}>
              {agents.map((name) => (
                <option key={name} value={name}>{agentDisplayName(name)}</option>
              ))}
            </select>
          </label>
          {/* 既存の権限モード select + 新規セッション button */}
        </form>
      );
    }
    ```
*   **Logic**:
    1. `option` の `value` はレジストリ名（`claudecode` / `cursor`）。表示だけ `agentDisplayName`。
    2. 既定は `agents` に `cursor` があれば `cursor`、無ければ先頭。空配列のときは `"cursor"` を state 初期値にし、option が空でも submit 値は `"cursor"`（App が通常 `["cursor"]` を渡す前提）。
    3. `onCreate` シグネチャを `(sandboxMode, agent)` に変更する（呼び出し側も同時更新）。

---

### 5. App 配線（REQ-C2 / REQ-C3 / REQ-C4）

#### [MODIFY] [App.test.tsx](features/web/web/src/App.test.tsx)

*   **追加／更新**:
    1. `listAgents` を mock。ready 表示時に `agent-select` の option が mock 結果と一致。
    2. `listAgents` が reject → フォールバックで `agent-select` に `cursor` のみ。
    3. create: agent `claudecode` 選択後に create → `createSession` が `{ agent: "claudecode", sandboxMode: ... }` で呼ばれる。
    4. 一覧ボタンの accessible name / text が  
       `/claudecode \/ workspace-write \/ active/` のように agent を含む（既存セッション fixture に `agent_name` を付与）。
    5. 既存の create / discard / 一覧テストは `NewSessionForm` の新 props・`onCreate` 引数増に合わせて更新。

#### [MODIFY] [App.tsx](features/web/web/src/App.tsx)

*   **Technical Design / Logic**:
    1. `const [agents, setAgents] = useState<string[]>(["cursor"]);`
    2. ログイン後または初回マウントで `listAgents()` を呼ぶ。成功時 `setAgents(names.length ? names : ["cursor"])`。失敗時（`ApiError` 含む）は `setAgents(["cursor"])` のまま（または明示セット）。
    3. `<NewSessionForm disabled={streaming} agents={agents} onCreate={handleCreateSession} />`
    4. `handleCreateSession(sandboxMode, agent)` 内:  
       `createSession(workDir, { sandboxMode, agent })`
    5. 一覧は既存どおり `formatSessionListLabel(view, i + 1)`（`view` に API の `agent_name` が載る）。欠落時はラベル関数が `unknown`。

---

### 6. agentd: `claudecode` 登録（REQ-C1）

#### [NEW] [agentd_claudecode_test.go](tests/integration/agentd/agentd_claudecode_test.go)

*   **Description**: ビルド済み `bin/agentd` で `claudecode` の登録有無を PATH で切り替えて検証する（実装の blank import より先に書き、現状は「claude があっても agents に出ない」でレッドになる想定）。
*   **ヘルパー**: 既存 `startAgentd` / `writeFakeAgent` / `prependPath` / `freePorts` を同パッケージから再利用。`writeFakeClaude(t, dir)` を追加し、`dir/claude` に `#!/bin/sh\nexit 0\n` を書く。
*   **テストケース**:
    1. `TestAgentdClaudeCodeRegistration/with_fake_claude`  
       - PATH 先頭に `agent` + `claude` のフェイクを置く。  
       - `client.ListAgents(ctx)` の名前集合に `"cursor"` と `"claudecode"` の両方を含む。  
       - （任意強化）`CreateSession(..., Agent: "claudecode", WorkDir: temp)` がエラーにならないこと。フェイクが即 exit する場合は agentservice の挙動に依存するため、**必須断言は ListAgents 含有**とし、CreateSession は「未知 agent エラーでない」範囲で可能なときだけ断言する。
    2. `TestAgentdClaudeCodeRegistration/without_claude`  
       - PATH 先頭に `agent` のみ（`claude` 無し）。  
       - `ListAgents` に `"claudecode"` が **含まれない**。  
       - `"cursor"` は含まれる。  
       - `CreateSession(..., Agent: "claudecode", ...)` はエラー。  
       - `CreateSession(..., Agent: "cursor", ...)` は成功。
*   **検証ポイント**: blank import が無いとケース 1 が失敗し続けること（迂回で別名前が出ないこと）。

#### [MODIFY] [main.go](features/agentd/main.go)

*   **Technical Design**:
    ```go
    import (
        // ...
        _ "github.com/axsh/arctic-tern/shared/libs/go/codingagent/claudecode" // registers "claudecode"
        _ "github.com/po-ku/personal-aidev-bridge/shared/libs/go/codingagent/cursor" // registers "cursor"
        // ...
    )
    ```
*   **Logic**:
    1. arctic-tern の `claudecode` を blank import するだけ。本リポジトリにアダプタを複製しない。
    2. `LookPath("claude")` 失敗時は upstream が `(nil, nil)` でスキップ。`agentd` 起動は継続。

---

### 7. web 統合: agents プロキシ（REQ-C2）

#### [MODIFY] [web_binary_test.go](tests/integration/web/web_binary_test.go) または [NEW] [web_agents_test.go](tests/integration/web/web_agents_test.go)

*   **テストケース** `TestWebProxiesAgentsList`:
    1. 実 `bin/agentd`（`startAgentd` + fake `agent`、必要なら fake `claude`）と `startWeb` を起動。
    2. ログイン済み client で `GET {webURL}/api/v1/agents`。
    3. 200 と JSON 配列。各要素に `name` がある。`"cursor"` を含む。
    4. fake `claude` を PATH に置いたサブテストでは `"claudecode"` も含む。
*   **検証ポイント**: front proxy が `/api/v1/agents` を落とさないこと（専用ハンドラ追加はしない）。

---

## Step-by-Step Implementation Guide

1. **ラベル（レッド→グリーン）**:
   *   `sessionListLabel.test.ts` を新契約に更新し失敗確認 → `sessionListLabel.ts` を修正。
2. **表示名（レッド→グリーン）**:
   *   `agentDisplayName.test.ts` → `agentDisplayName.ts`。
3. **listAgents / createSession 試験（レッド→グリーン）**:
   *   `agents.test.ts` 追加 → `agents.ts` 実装。`sessions.test.ts` に `claudecode` 明示ケース追加。
4. **NewSessionForm（レッド→グリーン）**:
   *   テスト更新 → props / select / `onCreate(sandbox, agent)` 実装。
5. **App（レッド→グリーン）**:
   *   `App.test.tsx` 更新 → `listAgents` 取得・フォールバック・`handleCreateSession` 配線・一覧ラベル回帰。
6. **agentd 統合試験を先に追加（レッド）**:
   *   `agentd_claudecode_test.go` を追加し、`./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "agentd" --specify "ClaudeCode"` でケース 1 が失敗することを確認。
7. **agentd blank import（グリーン）**:
   *   `features/agentd/main.go` に `claudecode` import を追加し、同 specify を再実行して PASS。
8. **web 統合 agents プロキシ**:
   *   `TestWebProxiesAgentsList` を追加し PASS。
9. **README（REQ-C5）** を更新。
10. **最終 Verification Plan** を実行する。
11. **総合判定（testing-rules §9）** を本計画書に記録する。

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
   *   **Log Verification**: Vitest で `sessionListLabel` / `agentDisplayName` / `agents` / `sessions`（claudecode body）/ `NewSessionForm` / `App`（agent 選択・フォールバック・一覧ラベル）が PASS。Go 単体（cursor 既存）も PASS。

2. **Integration Tests（agentd: claudecode 登録）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "agentd" --specify "ClaudeCode|Workspace"
   ```
   *   **Log Verification**: `with_fake_claude` で ListAgents に `claudecode`+`cursor`。`without_claude` で `claudecode` 無し・cursor 作成成功・claudecode 作成失敗。既存 Workspace 隔離も回帰 PASS。

3. **Integration Tests（web: agents プロキシ）**:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "Agents|WebChat|Binary"
   ```
   *   **Log Verification**: `GET /api/v1/agents` が web 経由で 200。既存チャット／バイナリ経路の回帰 PASS。

4. **E2E Tests**:
   *   **本計画では追加しない。** 理由: `tests/e2e/` に Playwright 基盤が未導入（`.gitkeep` のみ）。GUI の主証拠は Vitest（NewSessionForm / App）とし、バイナリ経路は agentd/web 統合で固定する。仕様も Playwright 導入を対象外としている。

### テスト項目設計（testing-rules §8）

#### ボトムアップ順序
1. `formatSessionListLabel`（agent 込み） / `agentDisplayName`
2. `listAgents` / `createSession` の agent 引数
3. `NewSessionForm`（選択 UI）
4. `App`（取得・フォールバック・create 配線・一覧）
5. `bin/agentd` ListAgents 登録（PATH 有無）
6. `bin/web` → agentd の `/api/v1/agents` プロキシ

#### 観点チェックリスト
| # | 観点 | 本計画 |
|---|------|--------|
| 1 | 正常系 | fake `claude` で agents に `claudecode`、UI 選択して create body に載る、ラベルに agent |
| 2 | 異常系 | `claude` 無しで未登録エラー、`listAgents` 失敗で UI は `cursor` フォールバック |
| 3 | 外部連携 | 実 `bin/agentd` / `bin/web`、CAWA ListAgents、PATH 上のフェイク CLI |
| 4 | データ | セッション `agent_name` が一覧に反映（API 応答） |
| 5 | 状態 | agents state 更新後に select option が変わる |
| 6 | 設定 | blank import の有無が登録集合に直結 |
| 7 | 副作用 | アダプタ非複製、Codex 非有効化、cursor 既定維持 |

#### セルフレビュー結果（§8.4）
1. **網羅性**: REQ-C1〜C6 と検証シナリオ 1〜4・6・7 を自動試験でカバー。シナリオ 5（実 Claude ターン SSE）は CI 非必須とし、登録＋作成経路で代替（実 CLI は導入後の手動確認に残す）。
2. **証拠の十分性**: ListAgents の名前集合、POST body の `agent`、DOM の `agent-select` value／ラベル文字列の一致を見る。
3. **迂回排除**: blank import 無しでは `with_fake_claude` が失敗する。UI は App DOM 経路と純関数の両方。
4. **依存**: 純関数 → API client → Form → App → agentd/web バイナリ。

### 先に書く試験（レッド記録用）

| 試験名 | 期待する初期失敗 |
| :--- | :--- |
| `formatSessionListLabel` agent 込みケース | 旧ラベル形式のまま一致しない |
| `listAgents` / NewSessionForm agent-select | モジュールまたは props 未実装 |
| `TestAgentdClaudeCodeRegistration/with_fake_claude` | blank import 前は `claudecode` が ListAgents に無い |
| `TestWebProxiesAgentsList` | （import 後は通るが）経路未カバーなら新規追加でレッド→実装後グリーン |

### 総合判定プロセス（testing-rules §9）

実装完了後、Verification Plan 全コマンド結果を踏まえ本節に総合判定結果を追記する。シナリオ 5 を自動試験していない場合は ⚠️ 条件付きとし、理由を明記する。

### 総合判定結果

**判定**: ⚠️ 条件付き確認完了

#### テスト結果サマリ
- `./scripts/process/build.sh` PASS（Vitest 含む）
- `agentd` 統合 `ClaudeCode|Workspace` PASS（`with_fake_claude` / `without_claude` + Workspace 回帰）
- `web` 統合 `Agents|WebChat|Binary` PASS（`TestWebProxiesAgentsList` + 回帰）
- 事実上スキップ: 0
- シナリオ 5（実 `claude` CLI での SSE ターン）は CI 対象外（計画どおり登録経路で代替）

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | なし |
| 2 | 部分的なエラー | ✅ | Vitest act 警告のみ（既存） |
| 3 | 迂回処理による偽成功 | ✅ | blank import 無しでは `with_fake_claude` が失敗する経路 |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | レジストリ名 `claudecode`、PATH 有無で登録切替 |
| 5 | テスト間の依存・順序問題 | ✅ | specify 単独 PASS |
| 6 | カバレッジの妥当性 | ✅ | REQ-C1〜C6。REQ-C7 は対象外 |
| 7 | 外部システムの状態 | ✅ | フェイク CLI + 実 bin/agentd・bin/web |

#### 判定理由
登録・UI 選択・プロキシ・一覧ラベルは自動試験で固定できた。実 Claude Code CLI でのターン SSE（検証シナリオ 5）はホスト依存のため未自動化であり、導入後の手動確認が残るため条件付きとする。

## Documentation

#### [MODIFY] [README.md](README.md)

*   **更新内容**:
    1. 冒頭の `bin/agentd` 説明に「Cursor に加え、PATH に `claude` があれば arctic-tern の `claudecode` も登録」と追記。
    2. 「導入前提 > 任意」に **Claude Code CLI（`claude`）** を追加。インストール後に Web UI のエージェント選択で Claude Code を選べる旨を 1〜2 文で書く。
    3. Cursor CLI 必須・Tailscale 必須は変更しない。

#### [MODIFY] [000-ClaudeCodeAgentSupport.md](../ideas/000-ClaudeCodeAgentSupport.md)

*   **更新内容**: 実装完了時、REQ-C6 を本計画で採用したこと、REQ-C7 を見送ったことを一行メモ（任意）。必須ではない。

#### `prompts/specifications`

*   当該フォルダは本リポジトリに無いため更新対象なし。
