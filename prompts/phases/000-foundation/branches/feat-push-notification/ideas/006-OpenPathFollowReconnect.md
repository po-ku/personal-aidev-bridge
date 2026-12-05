# 006: 開封時 follow の再接続（offset / clean EOF）

> **前提仕様**: [002-ReloadTurnFollow.md](002-ReloadTurnFollow.md)（REQ-R1〜R4 実装済み。開封時 `followActiveTurnAfterHistory`）  
> **関連**: [001-ChatUXImprovements.md](001-ChatUXImprovements.md)（送信中 disconnect→follow。`from` / backoff の正本）  
> **きっかけ**: Bugbot レビュー（high 2件）— open-path が送信中 follow と挙動不一致

## 1. 背景 (Background)

002 でセッション開封後に `followActiveTurnAfterHistory` が実行中ターンへ追従する。しかし送信中の再接続ループ（001 REQ-S2 / `handleSendMessage`）と比べて次の2点が欠けており、一時切断時に壊れる。

1. **イベント offset 未使用**  
   `onLogicalEventId` で `lastEventIdRef` を更新しているのに、`followMessageStream` へ渡す `from` が常に `null`。一時失敗後の再試行でターン先頭から再配信され、`makeApplyEvent` は text/tool を追記するため、アシスタント文・ツールブロックが重複する。

2. **clean EOF を idle 扱い**  
   `followMessageStream` が例外なし・`result` なしで返ると、backoff ループを抜けて即座に return する。プロキシやネットワーク切断は body を clean に閉じることが多く、再接続されず部分応答のまま固まる（リロード／通知ディープリンク開封で顕著）。

送信中経路は `from = lastEventIdRef.current` を渡し、`result` 無し終了では次の attempt に進む。開封時経路をそれに揃える。

---

## 2. 要件 (Requirements)

### 2.1 必須要件 (Must Have)

- **REQ-F1: 開封時 follow 再試行で `from` を使う**
  - `followActiveTurnAfterHistory` 内の各 `followMessageStream` 呼び出しで、`from` に `lastEventIdRef.current` を渡すこと（初回は `null` のままでよい）。
  - `onLogicalEventId` による `lastEventIdRef` 更新は維持すること。
  - 再試行で既受信分が再適用され、アシスタント本文やツールブロックが重複しないこと。
  - `from == null` の再試行時に送信中経路と同様の UI リセットが必要なら、開封時に安全な範囲でのみ揃える（履歴由来の既存メッセージを消さないこと）。

- **REQ-F2: `result` 無しの clean EOF は再接続する**
  - 開封時 follow が例外なく終了し、かつ `result`（または同等のターン完了）をまだ見ていない場合、idle として return せず、既存の `FOLLOW_BACKOFF_MS` ループで再試行すること。
  - 再試行条件・上限・abort / 401 / 409 の扱いは現状の開封時ループと整合させる（409 は静粛フォールバックのまま）。
  - 全 attempt 失敗時のみ短いエラー表示（既存メッセージでよい）。

- **REQ-F3: 送信中 follow との挙動整合**
  - offset 渡し・clean EOF 再試行の意味論は `handleSendMessage` の follow ループと揃えること。共通化は任意だが、開封時だけ弱い実装に戻さないこと。

### 2.2 任意要件 (Nice to Have)

- **REQ-FO1: follow ループの共通ヘルパ化**
  - 開封時と送信中の backoff / `from` / 401・409 処理を1関数に寄せる（本仕様の必須ではない）。

### 2.3 制約・対象外

- サーバ側 `/events` の `from` 契約変更は対象外（既存クエリをクライアントが正しく使う）。
- Bugbot medium（送信 HTTP エラーが follow 再接続に落ちる件）は本仕様の対象外。必要なら別仕様。
- Playwright E2E は対象外（フロント単体＋既存 Web 統合で検証）。

---

## 3. 実現方針 (Implementation Approach)

```mermaid
sequenceDiagram
  participant SPA
  participant Web as features/web
  participant Agentd

  SPA->>Web: GET .../events (from=null)
  Web->>Agentd: 透過 SSE
  Agentd-->>SPA: text (id=N), ... then clean EOF
  Note over SPA: sawResult=false, lastEventIdRef=N
  SPA->>SPA: backoff, do not treat as idle
  SPA->>Web: GET .../events?from=N
  Agentd-->>SPA: subsequent events / result
```

1. **`followActiveTurnAfterHistory`（`App.tsx`）**
   - `followMessageStream(..., null, ...)` を `followMessageStream(..., lastEventIdRef.current, ...)` に変更。
   - clean EOF 後の即 `return`（「Stream ended without result: treat as idle」）を削除し、ループ継続（`handleSendMessage` と同様）。
2. **重複防止**
   - `from != null` ならサーバが未受信分のみ返す前提で追記適用を継続。
   - `from == null` かつ既にライブ追記がある場合の扱いが必要なら、送信中経路のクリア方針を開封時向けに文書化して実装（履歴メッセージは保持）。
3. **テスト**
   - `App.test.tsx` に「途中まで event → reject/EOF → 再 follow で `from` 付き・本文非重複」「result 無し resolve → 再試行」を追加。

---

## 4. 検証シナリオ (Verification Scenarios)

1. **一時切断後の offset 再接続（重複なし）**
   1. 実行中ターンがあるセッションを開く（リロードまたは一覧選択）。
   2. 開封時 follow で text（および可能なら tool）が一部届く。
   3. ストリームが途中で切れる（例外または body 終了）。
   4. backoff 後に follow が再実行され、リクエストの `from` が直前の logical event id になる。
   5. 続きだけが追記され、同じ text/tool が二重表示にならない。
   6. `result` 後に streaming が終わり、待機状態に戻る。
2. **result 無し clean EOF**
   1. 開封時 follow が `result` を返さず正常終了する（モックで resolve）。
   2. 即座に idle にならず、backoff 内で再 follow が走る。
   3. 再 follow で `result` が来れば完了。来なければ上限後に短いエラー。
3. **409 / 停止 / 切替の回帰**
   1. 実行中ターン無し（409）は静粛フォールバックのまま。
   2. follow 中の停止・ワークスペース／セッション切替で abort される（002 REQ-R2/R3）。

---

## 5. テスト項目 (Testing for the Requirements)

| 要件 | 検証手段 |
| --- | --- |
| REQ-F1 | フロント単体: 開封 follow が途中失敗したあと、再呼び出しの第3引数 `from` が前回の logical id。本文が重複しない（`App.test.tsx`） |
| REQ-F2 | フロント単体: 初回 `followMessageStream` が `result` 無しで resolve しても、backoff 内で再呼び出しされる |
| REQ-F3 | 既存の送信中 disconnect→follow テストが落ちないこと |
| 回帰 | 002 の開封 follow / 409 静粛 / ディープリンク follow が落ちないこと |

### ビルド・全体検証

1. ビルド＋単体テスト:
   ```bash
   ./scripts/process/build.sh
   ```

2. Web 統合（開封 follow・チャット回帰）:
   ```bash
   ./scripts/process/integration_test.sh --categories "web" --specify "WebOpenFollow|WebChat|WebBinary|Skills|Workspace|WebPush"
   ```

3. agentd リグレッション（events 透過）:
   ```bash
   ./scripts/process/integration_test.sh --categories "agentd" --specify "Workspace|History|Discard|Proxy"
   ```

---

## 6. 実装結果（005 計画）

計画: [005-OpenPathFollowReconnect.md](../plans/005-OpenPathFollowReconnect.md)

| 検証 | 結果 |
| --- | --- |
| `./scripts/process/build.sh` | PASS（open-path reconnect 単体 3 ケース含む） |
| web 統合 `WebOpenFollow\|WebChat\|…` | PASS (10) |
| agentd 統合 `Workspace\|History\|…` | PASS (1) |

総合判定: ⚠️ 条件付き確認完了（Playwright 未導入のため実ブラウザ長ターンは未カバー）。
