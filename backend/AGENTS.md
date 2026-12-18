# backend の QR 受付トークン

以下は `backend/` 配下で QR 受付（`internal/checkin`）を扱うとき、または `CHECK_IN_TOKEN_KEYS` を入れ替えるときに適用します。

## 仕組み

- トークンは `base64url(HMAC-SHA256(鍵, salt || registration_id) の先頭16バイト)` です。`registration_id` は 8 バイトのビッグエンディアンで連結します。QR の中身は `GTCI1:<token>` です。
- D1 の `check_in_tokens` には鍵の版、salt、`SHA-256(token)` だけを保存します。トークンそのもの、鍵、鍵を含む値をログやエラーに出してはいけません。
- 発行（Public Worker）だけが鍵を使います。照合（Admin Worker）は保存したハッシュで引くので鍵は要りません。そのため、鍵束から外した版のトークンも、その行が残っている間は照合できます。
- 鍵束は Public Worker の Secret `CHECK_IN_TOKEN_KEYS` に、`版:鍵` をカンマ区切りで並べて入れます。先頭が現行の鍵です。鍵は base64 で 32 バイト以上、版は英数字・`-`・`_` で 32 文字以内です。版や鍵が重複していたり書式が誤っていたりすると、発行 API は 503 を返します。
- 現行の版の行には同じトークンを返します。それ以外の版の行は、次の発行で現行の鍵と新しい salt に載せ替わり、旧トークンは照合できなくなります。

## 鍵の入れ替え手順

鍵束の登録をだれが行うか、自動化するかはまだ決まっていません。決まるまでは次の手作業で行い、決まったらこの節を差し替えます。旧版の行の削除は、Public Worker の日次 Cron Trigger（04:00 JST）が行います。

- 周期は 180 日、旧鍵と並行する期間は 30 日です。
- 鍵の値はコマンド引数やファイルに残さず、`wrangler secret put` の入力として渡します。
- 登録する前に、鍵束の版名を目で確かめます。残すつもりの版名を打ち間違えると、その版は鍵束にないものとして扱われ、翌朝の Cron がその版の行をすべて削除します。
- 入れ替えた後は、Workers Logs で `retired check-in tokens` のログを確かめます。削除件数が想定どおりか、延期が何日も続いていないかを見ます。

1. 新しい版名（例: `k2027a`）と鍵（`openssl rand -base64 32`）を作ります。
2. 新しい鍵を先頭に置き、旧鍵を後ろに残した鍵束を登録します。

   ```sh
   # 入力: k2027a:<新しい鍵>,k2026b:<旧鍵>
   mise exec -- wrangler secret put CHECK_IN_TOKEN_KEYS --config wrangler.public.jsonc
   ```

   以後、参加者が QR を表示すると新しい鍵のトークンに載せ替わります。載せ替わる前の旧トークンも照合できます。
3. 30 日後に、鍵束から旧鍵を外します。

   ```sh
   # 入力: k2027a:<新しい鍵>
   mise exec -- wrangler secret put CHECK_IN_TOKEN_KEYS --config wrangler.public.jsonc
   ```

   鍵束にない版の行は、次の日次 Cron が削除し、その時点で旧トークンは照合できなくなります。削除された参加者には、次に QR を表示したときに現行の鍵で発行し直されます。公開中のイベントが開催中か 2 日以内に始まる日は、Cron が削除を翌日以降に延期します。鍵束が空か不正な日は何も削除しません。結果（削除件数か延期・中止の理由）は Worker のログに出ます。

### 鍵が漏れたとき

並行期間も延期も設けず、すぐに手順 1 を行います。続いて、漏れた鍵を入れずに新しい鍵だけの鍵束を登録し、漏れた版の行を手作業で削除します。日次 Cron はイベントの前後に削除を延期するので待ちません。削除した時点で、その版のトークンは照合できなくなります。受付当日であれば、参加者に QR を表示し直すよう案内します。

```sh
# 入力: k2027a:<新しい鍵>
mise exec -- wrangler secret put CHECK_IN_TOKEN_KEYS --config wrangler.public.jsonc
mise exec -- wrangler d1 execute go-tickets --config wrangler.admin.jsonc --remote --command "DELETE FROM check_in_tokens WHERE key_version = 'k2026b'"
```
