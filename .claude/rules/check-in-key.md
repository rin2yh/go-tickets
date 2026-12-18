---
paths:
  - "backend/internal/checkin/**"
  - "backend/cmd/public/**"
  - ".github/workflows/key-rotation-reminder.yml"
  - "wrangler.public.jsonc"
  - ".dev.vars.example"
---

# backend の QR 受付トークン

以下は `backend/` 配下で QR 受付（`internal/checkin`）を扱うとき、または `CHECK_IN_TOKEN_KEY` を入れ替えるときに適用します。

## 仕組み

- トークンは `base64url(HMAC-SHA256(鍵, salt || registration_id) の先頭16バイト)` です。`registration_id` は 8 バイトのビッグエンディアンで連結します。QR の中身は `GTCI1:<token>` です。
- D1 の `check_in_tokens` には鍵の版、salt、`SHA-256(token)` だけを保存します。トークンそのもの、鍵、鍵を含む値をログやエラーに出してはいけません。
- 発行（Public Worker）だけが鍵を使います。照合（Admin Worker）は保存したハッシュで引くので鍵は要りません。そのため、旧版のトークンも、その行が残っている間は照合できます。
- 鍵は Public Worker の Secret `CHECK_IN_TOKEN_KEY` に `版:鍵` を1つだけ入れます。鍵は base64 で 32 バイト以上、版は英数字・`-`・`_` で 32 文字以内です。書式が誤っている間、発行 API は 503 を返し、起動時のログに誤りの種類（版がない、変数名ごと貼った、`<…>` のまま、カンマ区切り＝旧形式など）が出ます。旧名の `CHECK_IN_TOKEN_KEYS` は読みません。
- Public Worker は現行の版を初めて見た時刻を `check_in_key_versions` に記録します（発行時と日次 Cron 時）。あわせて鍵の fingerprint（鍵の HMAC の先頭 8 バイト）を記録し、記録済みの版名に別の鍵が入っていれば発行 API は 503 を返します。鍵を替えるときは必ず新しい版名にします。
- 現行の版の行には同じトークンを返します。それ以外の版の行は、次の発行で現行の鍵と新しい salt に載せ替わり、旧トークンは照合できなくなります。旧鍵は要りません。
- 現行の版を記録してから 30 日が経つと、Public Worker の日次 Cron Trigger（04:00 JST）がそれ以外の版の行を削除します。公開中のイベントが開催中か 2 日以内に始まる日は、翌日以降に延期します。30 日と 2 日はコードの定数です。

## 鍵の入れ替え手順

- 周期は 180 日です。期限が来ると `key-rotation-reminder.yml` が Issue を起票します。
- 鍵の値はコマンド引数やファイルに残さず、`wrangler secret put` の入力として渡します。
- 鍵を戻すときも、使ったことのない新しい版名で登録します。以前の版名に戻すと、保持期間はその版を最初に記録した時刻から数えるため 30 日の猶予がなく、多くの場合は翌朝の Cron が新しい版の行を削除します。

1. 新しい版名（例: `k2027a`。使ったことのない名前）と鍵（`openssl rand -base64 32`）を作り、登録します。旧鍵は残しません。

   ```sh
   # 入力: k2027a:<新しい鍵>
   mise exec -- wrangler secret put CHECK_IN_TOKEN_KEY --config wrangler.public.jsonc
   ```

   以後、参加者が QR を表示すると新しい鍵のトークンに載せ替わります。載せ替わる前の旧トークンも 30 日間は照合できます。
2. 30 日後の削除は自動です。Workers Logs で `retired check-in tokens` のログ（保持期限、延期、削除件数）を確かめます。
3. `key-rotation-reminder.yml` の `LAST_ROTATED_ON` を登録した日に更新し、Issue を閉じます。

### 鍵が漏れたとき

30 日も延期も待たず、すぐに新しい版名で手順 1 を行い、漏れた版の行を手作業で削除します。削除した時点で、その版のトークンは照合できなくなります。削除された参加者には、次に QR を表示したときに新しい鍵で発行し直されます。受付当日であれば、参加者に QR を表示し直すよう案内します。

```sh
# 入力: k2027a:<新しい鍵>
mise exec -- wrangler secret put CHECK_IN_TOKEN_KEY --config wrangler.public.jsonc
mise exec -- wrangler d1 execute go-tickets --config wrangler.admin.jsonc --remote --command "DELETE FROM check_in_tokens WHERE key_version = 'k2026b'"
```
