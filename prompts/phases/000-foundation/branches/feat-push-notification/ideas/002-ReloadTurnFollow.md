# 002: 画面リロード／再選択後の実行中ターン自動追従

> **前提仕様**: [001-ChatUXImprovements.md](001-ChatUXImprovements.md)（必須 REQ-U1/S1/S2/K1/K2/B1 実装・検証済み。任意 REQ-SO1 を本仕様で必須化）  
> **関連**: [000-PushNotifyURLAndLaunchParams.md](000-PushNotifyURLAndLaunchParams.md)（ディープリンクでセッションを開く経路）

## 0. 直前仕様の検証結果（verify-and-specify-next）

確かめた対象: `001-ChatUXImprovements`（計画 `plans/001-ChatUXImprovements.md`）。

| 要件 | 判定 | 根拠（自分で実行／読んだもの） |
| --- | --- | --- |
| REQ-U1 概算 context | 満たしている | `contextUsage.ts` / 単体、`ChatView` の `chat-context-usage`、`App` の result 適用。`./scripts/process/build.sh` PASS |
| REQ-S1 keep-alive | 満たしている | `keepalive.go`（15s `: ping`）、`TestWrapSSEKeepAlive_*` PASS |
| REQ-S2 送信中 follow | 満たしている | `followMessageStream`、`App` 再接続ループ、`App.test` の disconnect→follow。統合はモック中心（計画どおり） |
| REQ-K1 / K2 スキル | 満たしている | `internal/skills`、`GET /api/web/skills`、`ChatView` サジェスト、`TestWebSkillsList` PASS |
| REQ-B1 送信ボタン | 満たしている | `.chat-action` min-height 44px、単体で class 確認 |
| REQ-SO1 リロード追従 | 未実装（任意のまま） | セッション選択は履歴のみ。follow は送信中切断の経路だけ |
| REQ-KO1 キーボード | 未実装（任意のまま） | Esc 閉じのみ。↑↓ Enter なし |

**ビルド／統合（再実行）**:

1. `./scripts/process/build.sh` → PASS（フロント 46、web/agentd 単体含む）
2. `./scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary|Skills|Workspace|WebPush"` → PASS（8）
3. `./scripts/process/integration_test.sh --categories "agentd" --specify "Workspace|History|Discard|Proxy"` → PASS（1）

**総合**: 001 必須は問題なし。直しの仕様は不要。次は先送りだった **REQ-SO1（リロード後の実行中ターン追従）** を実装対象にする。

---

## 1. 背景 (Background)

001 により、送信直後のストリームが不意切断しても `GET /api/v1/sessions/{id}/events` で続きを取れる。しかし **ページリロード**、**別タブからディープリンクで開き直し**、**セッション一覧から再選択** したときは履歴 GET だけで終わり、実行中ターンがあっても画面上は静止したままになる。

モバイルでは Push 通知タップやブラウザ再起動で SPA が冷起動することが多く、実行中ターンの追従が無いと「止まっている」ように見える。001 で用意した `followMessageStream` を、セッションを開いた直後にも使う必要がある。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-R1: セッション開封時に実行中ターンへ follow**
  - 次のいずれかでセッションのチャットを開いた直後（履歴表示のあと）に、実行中ターンがあれば追従を開始すること。
    1. セッション一覧からの選択
    2. ディープリンク起動（`/?work_dir=...&session=...`）による自動選択
  - 追従手段は既存の `GET /api/v1/sessions/{id}/events`（`followMessageStream`）とする。`from` は初期は省略（またはサーバ契約に合わせた「先頭から／未受信分」）。
  - 追従中は既存どおり `streaming === true` とし、停止ボタンでキャンセルできること（キャンセルは既存 `cancelTurn` + Abort。follow を打ち切る）。

- **REQ-R2: 実行中ターンが無いときの静粛なフォールバック**
  - follow が `409`（`no active turn` 等）または同等の「実行中ターン無し」を返した場合、エラーを大きく出さず、履歴表示のまま待機状態（`streaming === false`）にすること。
  - ネットワーク一時失敗は短く再試行してよい（回数・backoff は 001 の送信中再接続と揃えてよい）。最終失敗時のみ短いエラー表示。

- **REQ-R3: 二重ストリーム禁止**
  - 同一セッションで送信中ストリームと開封時 follow が同時に走らないこと。開封時 follow 開始前に、当該セッション向けの既存 AbortController があれば abort する。
  - ワークスペース切替・別セッション選択時は、進行中の follow を abort すること（既存の切替時 abort と同等）。

- **REQ-R4: イベント適用の一貫性**
  - follow で届く `text` / `tool_*` / `result` / `error` は、送信時ストリームと同じ `applyEvent` 経路で UI に反映すること。
  - `result` 時は 001 の概算 context（REQ-U1）も付与すること。
  - keep-alive comment / `progress` は本文に出さない（001 のまま）。

### 2.2 任意要件 (Nice to Have)

- **REQ-RO1: スキル候補のキーボード操作（旧 REQ-KO1）**
  - ↑↓ で候補移動、Enter で確定。本仕様の必須からは外す（001 任意のまま。必要なら別仕様）。

- **REQ-RO2: 実行中インジケータ**
  - セッション一覧で「ターン実行中」が分かれば表示する（status API が無い場合は follow 接続中のみ UI 上で streaming 表示で足りる）。

### 2.3 制約・対象外

- arctic-tern / agentd に新しい「実行中フラグ」API を必須追加しない（仮の検知は下記）。必要になったら backlog 決着後に昇格。
- Playwright E2E 基盤の導入は本仕様の対象外（単体＋統合で検証）。
- Push ペイロードや通知 URL の変更は対象外。

### 2.4 仮の決定

- **実行中ターンの検知**: セッションを開いたら履歴の後に follow を試し、`409` なら追従しない。  
  参照: `backlog:a4994e0e-94e1-4665-84f0-2375152d248b`

---

## 3. 実現方針 (Implementation Approach)

```mermaid
sequenceDiagram
  participant SPA
  participant Web as features/web
  participant Agentd

  SPA->>Web: GET .../messages?work_dir= (history)
  Web->>Agentd: 透過
  Agentd-->>SPA: 履歴 JSON
  SPA->>Web: GET .../events (follow)
  alt 実行中ターンあり
    Web->>Agentd: 透過 SSE
    Agentd-->>SPA: text/tool/result...
    SPA->>SPA: streaming=true, applyEvent
  else 409 no active turn
    SPA->>SPA: streaming=false（履歴のまま）
  end
```

1. **共通ヘルパ**（例: `startFollowIfActive(session, workDir)`）を `App.tsx` に切り出し、`handleSelectSession` とディープリンク完了後の両方から呼ぶ。
2. 履歴取得成功後に `setStreaming(true)` し follow 開始。409 なら `setStreaming(false)` して return。
3. `from` 初期値は `null`（履歴とライブの重複は、サーバが実行中ターンの未配信分のみ返す前提。重複テキストが観測されたら履歴マージ方針を計画で具体化する）。
4. 既存の送信中 follow ループ（REQ-S2）とヘルパを可能な範囲で共有し、backoff / 409 処理の二重実装を避ける。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **実行中ターンがある状態でリロード相当**
   1. セッションで長いターンを開始する（ツール待ちなどで完了前にする）。
   2. SPA をリロードする、または同じ `work_dir`+`session` のディープリンクで開き直す。
   3. 履歴が表示されたあと、ストリーミング表示（停止ボタン）になり、続きのテキスト／ツールが追記される。
   4. ターン完了で `result` と概算 context が出て待機状態に戻る。
2. **実行中ターンが無い**
   1. 完了済みセッションだけを開く。
   2. 履歴のみ表示され、誤って長時間 streaming にならない（409 で静か終了）。
3. **停止**
   1. 開封後 follow 中に「停止」を押すと追従が止まり、新規 follow が走らない。
4. **切替**
   1. follow 中に別ワークスペース／別セッションへ切り替えると、前の follow が abort される。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
| --- | --- |
| REQ-R1 | フロント単体: セッション選択後に `followMessageStream` が呼ばれ、イベントがチャットに載る（`App.test.tsx`） |
| REQ-R1（ディープリンク） | フロント単体: launch params でセッション自動選択後にも follow が走る |
| REQ-R2 | フロント単体: follow が 409 のとき streaming に留まらず、大きなエラーを出さない |
| REQ-R3 | フロント単体: 切替／キャンセルで AbortSignal が立つ。送信中と開封 follow の競合が無いこと |
| REQ-R4 | 既存 contextUsage / ChatView テストの回帰 + follow 経由の result で末尾概算が出ること |
| 回帰 | 001 の送信中 disconnect→follow、skills、push が落ちないこと |

### ビルド・全体検証

1. ビルド＋単体テスト:
   ```bash
   ./scripts/process/build.sh
   ```

2. Web 統合（チャット・スキル・既存）:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebChat|WebBinary|Skills|Workspace|WebPush"
   ```

3. agentd リグレッション:
   ```bash
   ./scripts/process/integration_test.sh --categories "agentd" --specify "Workspace|History|Discard|Proxy"
   ```

4. （可能な範囲）実行中ターン + follow の統合:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "Follow|Events|Chat"
   ```
   新規ケースを足す場合は偽 agentd で「履歴のあと `/events` が SSE を返す／409 を返す」をシミュレートする。
