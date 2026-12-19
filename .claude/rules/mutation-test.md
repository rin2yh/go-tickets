---
paths:
  - "backend/**/*.go"
  - ".gomuignore"
  - ".github/workflows/mutation.yml"
  - "scripts/mutation-comment.sh"
---

# 変異テスト（gomu）のルール

backend の本番のコードに変異を入れ、テストが落ちるか（変異を殺せるか）を見る。道具は `go tool gomu`（`backend/go.mod` の tool）。

## 対象

- 対象は `backend/internal/` と `backend/x/` の本番のコード。除外はリポジトリの根の `.gomuignore` に理由とともに書く
- gomu は対象のパスの直下に `.git` が無いと差分を取れず全体を流すので、タスクと CI はリポジトリの根を対象にする
- `_test.go` は変異の対象にならない

## 走らせ方

- 変えたファイルだけ: `mise run mutation-changed`（基準は `BASE_SHA`、無ければ `origin/main` との分岐点）。全体は `mise run mutation`。手元で流してよい範囲と、流した後の片付けはスキル `disk-cleanup` に従う
- 報告の形式は `GOMU_OUTPUT` で選ぶ（`console`・`json`・`html`。既定は `console`）。例: `GOMU_OUTPUT=html mise run mutation-changed`
- 報告（`mutation-report.*`）と履歴（`.gomu_history.json`）は実行した `backend/` にでき、Git では無視する
- `mutation-report.json` の件数は `statistics`（`killed`・`survived`・`notViable`・`mutationScore`）を読む。v0.3.0 では最上位の `killedMutants` が 0 のままになる

## CI

- `.github/workflows/mutation.yml` が走らせる。必須チェックではない
- PR: backend を変えた PR で、変えたファイルだけを流す。score が低くても、gomu が失敗しても PR は落とさない。`mutation-report.json` を artifact（`mutation-report-changed`）に残す
- 週次（月曜 03:17 JST）と手動（workflow_dispatch）: 全体を流し、`mutation-report.json` を artifact（`mutation-report-full`）に残す
- 閾値は置かない。score は週次の結果で推移を見る

## PR のコメント

- PR では、`comment` の job が結果を PR のコメントに載せる。本文は `scripts/mutation-comment.sh` が `mutation-report.json` から作る。形は octocov のコメント（Code Metrics Report）にそろえる
- コメントは PR に 1 つだけ。末尾の目印 `<!-- mutation-report -->` を含む github-actions[bot] のコメントを探し、あれば更新する。目印を変えると古いコメントが残る
- 中身（上から）:
  - 表: Mutation Score と Survived の、main・この PR・差。Score はこの実行へのリンク
  - Details（たたむ）: Files・Mutants・Killed・Survived・Timed out・Not viable を diff の枠で。よくなった行は `+`、悪くなった行は `-`
  - ファイルごとの Mutation Score・差・Survived（main との差）。ファイル名は PR の head の blob へのリンク
  - Surviving mutants: 生き残った変異の短い説明と、何をすればよいか（テストを足す、または「生き残りの扱い」に従い「受け入れた生き残り」に載せる。どちらも PR の head の blob へのリンク）。表は「場所（行へのリンク）・テストが落ちなかった書き換え（何を何にしたか）・その行のソース」。上位 10 件を見せ、残りは「ほか M 件」でたたむ。main より増えた分に 🆕 を付ける
  - 末尾の注記: main の基準の日付と commit、timed out があればその件数と score への数え方、`Reported by gomu` と目印
- 書き換えの文は gomu の `original`・`mutated`・`type` から組み立て、行のソースは checkout した Go のファイルから読む（gomu v0.3.0 の報告には関数名も前後のソースも入らない）
- 差は main の基準との比べ。基準は main の週次（または手動）の全体の実行のうち成功した最新のものの `mutation-report-full` で、PR で流したファイルだけを比べる。基準は最大 1 週間古いので、差は目安として読む。基準が取れないとき（全体の実行が無い・artifact の期限切れ）は差を `-` にし、その旨を書く
- 🆕 は、行番号が main とずれるので、ファイル・種類・書き換えの組で数えて main より多い分とする（目安）
- score は gomu と同じく killed / (全体 - not viable)。timed out は殺せなかった側に数える。CI は手元より遅く、手元では殺せる変異が timed out になることがある
- 対象のファイルが無い PR（テストだけを変えた PR など）は、コメントを新しく出さない。前の push で出したコメントがあれば「対象なし」に書き換える。gomu が報告を書く前に失敗したときは、その旨を出す
- gomu は PR のコードを動かすので、`changed` の job には読み取りの権限しか与えない。コメントを書く `comment` の job は PR のテストを動かさず（checkout は script と Go のソースだけで、ソースは読むだけ）、`actions: read`・`contents: read`・`pull-requests: write` だけを持つ
- fork からの PR はトークンが読み取りだけになるので、`comment` の job を飛ばす。`pull_request_target` と秘密は使わない
- 本文を手元で確かめるときは `scripts/mutation-comment.sh backend/mutation-report.json` を流す（2 つ目の引数に main の報告を渡すと差も出る）

## 生き残りの扱い

生き残った変異は、次のどれかで片付ける。

1. テストを足して殺す（基本）
2. 同等変異として受け入れ、下の表に載せる
3. コードが要らないと分かれば、コードを消す

同等変異（振る舞いが変わらない、またはテストで確かめる値打ちがない）として受け入れてよいのは、次のようなもの。

- ログの文言・ログの呼び出しそのもの（`log.Printf` の文字列、呼び出しの削除）
- 利用者に返さないエラーの文言（`fmt.Errorf("…: %w", err)` の前置きの文字列）。利用者に返すエラーコード（`"ticket_types_required"` など）は受け入れない
- `Content-Type` など、ヘッダーの値を変えても既存のテストの範囲で振る舞いが変わらないもののうち、別の層（E2E など）で確かめているもの
- 結果に影響しない最適化（容量の指定、早期 return で同じ結果になるもの）

受け入れるときは、表に 1 行足す。行番号は変わるので使わず、関数で指す。

## 受け入れた生き残り

| パッケージ | 関数 | 変異の種類 | 理由 |
|---|---|---|---|
| `internal/auth` | `New` | 秘密鍵の空の判定 `== ""` を `<= ""` に（conditional_binary） | 文字列は `""` 以下なら `""` だけなので、判定が変わらない |
| `internal/auth` | `New` | 起動時のエラーの文言を `""` に（string_literal、3 件: 秘密鍵・authorized party・HTTP client） | 利用者に返さない起動の設定の誤り。テストはエラーの有無で確かめる |
| `internal/auth` | `New` | authorized party の空の判定 `!= ""` を `> ""` に（conditional_binary） | 文字列は `""` でなければ `""` より大きいので、判定が変わらない |
| `internal/auth` | `New` | Clerk に渡す authorized party の一覧への追加を削除（assignment_removal） | Clerk の照合が空になっても、`Wrap` が `hasAuthorizedParty` で同じ照合をするので 401 のまま（重ねた検査） |
| `internal/auth` | `New` | authorized party の件数の判定 `== 0` を `<= 0` に（conditional_binary） | `len` は負にならないので、判定が変わらない |
| `internal/auth` | `New` | Clerk API URL の空の判定 `!= ""` を `> ""` に（conditional_binary） | 文字列は `""` でなければ `""` より大きいので、判定が変わらない |
| `internal/auth` | `isPublicRead` | `/api/events/` の前置きの判定を false・前置きを `""`・ブロックを空に（3 件） | 路は必ず `/` で始まり、前置きを外さない segment には `/` が残るので、続く `!strings.Contains(segment, "/")` で false になる（重ねた検査） |
| `internal/auth` | `isPublicRead` | segment の空の判定 `!= ""` を `> ""` に（conditional_binary） | 文字列は `""` でなければ `""` より大きいので、判定が変わらない |
| `internal/auth` | `Authenticated` | 利用者 ID の空の判定 `== ""` を `<= ""` に（conditional_binary） | 文字列は `""` 以下なら `""` だけなので、判定が変わらない |
| `internal/profile` | `Store.Name` | `len(user.PublicMetadata) > 0` の `>` → `!=` | 長さは負にならないので同じ結果 |
| `internal/profile` | `Store.Name` | `name == ""` → `name <= ""` | 文字列で `< ""` は成り立たないので同じ結果 |
| `internal/profile` | `Store.writeMetadata` | `json.Marshal(map[string]string…)` の `err != nil` の分岐（条件の置き換え・削除・`return err` → `return nil`） | 文字列の map の Marshal は失敗しないので到達しない |
| `internal/profile` | `Handler.Save` | 入力の `json:"name"` タグの削除 | タグが無くても大文字小文字を区別せずフィールド名で一致するので、同じ入力を受ける |
| `internal/profile` | `Handler.Save` | `name == ""` → `name <= ""` | 文字列で `< ""` は成り立たないので同じ結果 |
| `internal/event` | `SQLCommand.CreateEvent`・`UpdateEvent` | 公開状態の空の判定 `== ""` を `<= ""` に（conditional_binary、2 件） | 文字列は `""` 以下なら `""` だけなので、判定が変わらない |
| `internal/event` | `SQLCommand.UpdateEvent`・`DeleteEvent` | `RowsAffected` のエラーの判定を false・ブロックを空・エラーを nil に（6 件） | SQLite の driver は `RowsAffected` でエラーを返さない |
| `internal/event` | `SQLCommand.UpdateEvent`・`DeleteEvent` | 更新・削除した行数の判定 `== 0` を `<= 0` に（conditional_binary、2 件） | 行数は負にならないので、判定が変わらない |
| `internal/event` | `SQLQuery` の各関数 | `fmt.Errorf` の前置きの文言を `""` に（string_literal、3 件） | 利用者に返さないエラーの文言。テストはエラーの有無と種類で確かめる。`SQLCommand` の `dbError` の前置きは、閉じた DB のテストで文言まで確かめる |
| `internal/event` | `ErrNotFound`・`ErrIncomplete`・`ErrTicketTypesRequired`・`ErrInvalidRegistrationPeriod` | エラーの文言を `""` に（string_literal、4 件） | 利用者には返さない。ハンドラは `errors.Is` で見て、自分のコード（`"not_found"` など）を返す。DB の誤りとの照合は `dbErrors` の文字列で行い、Err の文言は使わない |
| `internal/event` | `Handler.CreateEvent`・`UpdateEvent`・`eventBody.input` | エラーコードの空の判定 `!= ""` を `> ""` に（4 件）、`== ""` を `<= ""` に（1 件）（conditional_binary） | 文字列は `""` でなければ `""` より大きく、`""` 以下なら `""` だけなので、判定が変わらない |
| `internal/event` | `Handler.CreateEvent`・`UpdateEvent` | 公開状態の判定 `== StatusPublished` を `>= StatusPublished` に（conditional_binary、2 件） | `eventBody.input` が公開状態を `"draft"` と `"published"` に限り、`"draft"` は `"published"` より小さいので、判定が変わらない |
| `internal/event` | `eventBody` | `name`・`description` の JSON タグを `""` に（string_literal、2 件） | `encoding/json` はキーを大文字小文字を区別せずに照らすので、フィールド名 `Name`・`Description` でも同じキーを読む |
| `internal/event` | `eventBody.input` | 名前・公開状態の空の判定 `== ""` を `<= ""` に（conditional_binary、2 件） | 文字列は `""` 以下なら `""` だけなので、判定が変わらない |
| `internal/event` | `validTimestamp` | 接尾辞 `"Z"` を `""` に（string_literal） | `time.Parse` が UTC（`time.UTC`）を返すのは接尾辞が `Z` のときだけなので、先の UTC の判定で同じ結果になる（重ねた検査） |
| `internal/event` | `validatePublished` | 説明の空の判定 `== ""` を `<= ""` に（conditional_binary） | 文字列は `""` 以下なら `""` だけなので、判定が変わらない |
| `internal/event` | `eventID` | 失敗のときに返す id `0` を `1` に（boundary_value） | 呼び元は `ok` が false なら id を使わない |
| `internal/event` | `SQLQuery.one` | 件数の判定 `== 0` を `<= 0` に（conditional_binary） | `len` は負にならないので、判定が変わらない |
| `internal/event` | `SQLQuery.read` | 公開状態の絞り込みの表の別名 `"e"` を `""` に（string_literal） | `publication_status` は `events` にしか無いので、別名が無くても同じ列を指す |
| `internal/event` | `SQLQuery.read` | 前の行と同じイベントかの判定 `!=` を `<` に・件数 `== 0` を `<= 0` に（conditional_binary、2 件） | 行は生成クエリの `ORDER BY e.id` で id の昇順に来るので `!=` と `<` は同じ。`len` は負にならない |
| `internal/event` | `registrationCounts` | イベントの絞り込み（`eventID != nil` の判定を false・ブロックを空・`mods` への追加を外す、3 件） | 読む行を減らすだけ。件数は券種 ID で引くので、他のイベントの券種の件数が混じっても結果は変わらない |
| `internal/event` | `registrationCounts` | `scan` の `db:"ticket_type_id"`・`db:"count"` タグを `""` に（string_literal、2 件） | `scan.StructMapper` はタグが無いとフィールド名を snake_case にした列名で照らすので、同じ列を読む |
| `internal/event` | `registrationCounts` | `COUNT(*)` の `*` を `""` に（string_literal） | SQLite は引数の無い `COUNT()` を `COUNT(*)` と同じに扱う |
| `internal/checkin` | `ParseKey`・`validVersion`・`Handler.Attendees`・`Handler.CheckIn` | 空文字との比較 `== ""` → `<= ""`、`!= ""` → `> ""` | 文字列で `< ""` は成り立たないので同じ結果 |
| `internal/checkin` | 全体 | `fmt.Errorf` の書式（`"…: %w"`）を `""` に | 包む文は記録のためだけで、呼び手は番兵の誤りか否かで分ける。番兵でない誤りはどれもハンドラで `database_error` になる。`QR check-in tokens unavailable` の記録の文も同じ |
| `internal/checkin` | `newToken`・`SQLTokens.Issue`・`currentToken` | `rand.Read` の誤りの分岐（条件の置き換え・削除・`return err` → `return nil`・`""` の置き換え） | `crypto/rand` の Read は失敗しないので到達しない |
| `internal/checkin` | `currentToken` | 誤りを返す所の `return …, false, err` の `false` → `true` | 呼び手は誤りがあれば `settled` を見ずに返すので同じ結果 |
| `internal/checkin` | `currentToken` | 置き換えた行数の `changed != 1` → `<`・`<=`・`!= 2`、置き換えに負けたときの `""` の置き換え、置き換えたときの `true` → `false` | どれも置き換えのあとの読み直しに回るだけで、読み直すと同じトークンを返す。行数は主キーなので 0 か 1 |
| `internal/checkin` | `currentToken` | 行の読み込みの誤りの分岐（条件の置き換え・削除・`""` の置き換え） | 書き込みは通って読み込みだけが失敗する状態を作れない。分岐を外しても、版が空のまま置き換えに回り、置き換えられず誤りで終わる（重ねた検査） |
| `internal/checkin` | `SQLTokens.Issue` | 申し込みが無い（`sql.ErrNoRows`）・有効でない（`!active`）の分岐の削除 | トークンの書き込みと読み込みが同じ条件（利用者・`status = 'active'`）で絞るので、行が無く `ErrNotFound` になる（重ねた検査） |
| `internal/checkin` | `recordKey` | 版の記録の書き込みの誤りの分岐（条件の置き換え・削除） | 書き込みに失敗すると、続く読み込みが行を見つけられず誤りになる（重ねた検査） |
| `internal/checkin` | `SQLTokens.Resolve` | トークンの形が違うときの `if !ok` の中を空に | 形の違うトークンのハッシュは保存したどのハッシュにも当たらず、同じく `ErrTokenNotFound` になる（重ねた検査） |
| `internal/checkin` | `SQLQuery.Attendees` | 件数・総数・一覧の問い合わせの誤りの分岐（条件の置き換え・削除） | 同じ表を読むので、1 つの問い合わせだけを失敗させられない。総数は一覧と同じ生成クエリを数えるので、一覧だけが失敗することもない。分岐を外しても、続く問い合わせが同じく失敗する（重ねた検査） |
| `internal/checkin` | `SQLQuery.Attendees` | 件数の `scan` の `db:"active"`・`db:"checked_in"` タグを `""` に（string_literal、2 件） | `scan.StructMapper` はタグが無いとフィールド名を snake_case にした列名で照らすので、同じ列を読む |
| `internal/checkin` | `SQLQuery.Attendees` | `COUNT(*)` の `*` を `""` に（string_literal、2 件） | SQLite は引数の無い `COUNT()` を `COUNT(*)` と同じに扱う |
| `internal/checkin` | `SQLQuery.Attendees` | 並びの 2 つ目の鍵 `r.id` の列名を `""` に（string_literal） | 名前が同じ行だけに効く。SQLite は同じ名前の行を読んだ順（主キーの順）のまま返すので、テストの SQLite では殺せない。SQL は順を保証しないので要る |
| `internal/checkin` | `SQLTokens.DeleteRetired`・`currentToken` | `RowsAffected` の誤りの分岐（条件の置き換え・削除・`""` の置き換え） | SQLite の `RowsAffected` は失敗しないので到達しない |
| `internal/checkin` | `pathID`・`pathIDs` | 失敗のときに返す ID の `0` → `1` | 失敗のときは呼び手が ID を使わずに返す |
| `internal/checkin` | `Handler.CheckIn`・`TokenHandler.Resolve` | 入力の `json:"method"`・`json:"token"` タグの削除 | タグが無くても大文字小文字を区別せずフィールド名で一致するので、同じ入力を受ける |
| `internal/ticket` | `SQLCommand.Cancel` | `fmt.Errorf` の前置きの文言を `""` に（string_literal） | 届かない `RowsAffected` の誤りの文言。利用者には返さない。`dbError` を通る誤りと `Status`・`Registrations` の読み取りの誤りの前置きは、閉じた DB のテストで文言まで確かめる |
| `internal/ticket` | `SQLCommand.UpdateTicketType`・`DeleteTicketType`・`Cancel` | `RowsAffected` のエラーの判定を false・ブロックを空・エラーを nil に（7 件） | SQLite の driver は `RowsAffected` でエラーを返さない |
| `internal/ticket` | `SQLCommand.UpdateTicketType`・`DeleteTicketType`・`Cancel` | 更新・削除した行数の判定 `== 0` を `<= 0` に（conditional_binary、3 件） | 行数は負にならないので、判定が変わらない |
| `internal/ticket` | `SQLQuery.AdminRegistrations` | 定員・件数・絞り込みの件数の読み取りのエラーの判定を false・ブロックを空に（6 件） | 後の読み取りも同じ表を読むので、どの段で無視しても同じ誤りを返す |
| `internal/ticket` | `SQLQuery.AdminRegistrations` | 一覧の読み取りのエラーの判定を false・ブロックを空・エラーを nil に（3 件） | 同じ条件の絞り込みの件数の読み取りが先に通っているので、テストの SQLite では失敗しない |
| `internal/ticket` | `SQLQuery.AdminRegistrations` | 件数の `scan` の `db:"total"`・`db:"active"`・`db:"cancelled"` タグを `""` に（string_literal、3 件） | `scan.StructMapper` はタグが無いとフィールド名を snake_case にした列名で照らすので、同じ列を読む |
| `internal/ticket` | `SQLQuery.AdminRegistrations` | `COUNT(*)` の `*` を `""` に（string_literal、2 件） | SQLite は引数の無い `COUNT()` を `COUNT(*)` と同じに扱う |
| `internal/ticket` | `SQLQuery.AdminRegistrations` | 券種の絞り込みの空の判定 `!= ""` を `> ""` に（conditional_binary） | 文字列は `""` でなければ `""` より大きいので、判定が変わらない |
| `internal/ticket` | `SQLQuery.AdminRegistrations` | 並びの 2 つ目の鍵 `r.id` の列名を `""` に（string_literal） | 申込日時が同じ行だけに効く。SQLite は同じ日時の行を読んだ順（主キーの順）のまま返すので、テストの SQLite では殺せない。SQL は順を保証しないので要る |
| `internal/ticket` | `Handler.Register`・`AdminRegistrations`・`CreateTicketType`・`UpdateTicketType`・`validName` | 文字列の空の判定 `== ""`・`!= ""` を `<= ""`・`> ""` に（conditional_binary、5 件） | 文字列で `< ""` は成り立たないので、判定が変わらない |
| `internal/ticket` | `Handler.CreateTicketType`・`UpdateTicketType` | 入力の `json:"name"`・`json:"capacity"` タグを `""` に（string_literal、4 件） | `encoding/json` はキーを大文字小文字を区別せずに照らすので、フィールド名 `Name`・`Capacity` でも同じキーを読む |
| `internal/ticket` | `pathID` | 失敗のときに返す id `0` を `1` に（boundary_value） | 呼び元は `ok` が false なら id を使わない |
| `internal/ticket` | `invalidRange` | 開始・終了の解析の失敗の判定の `\|\|` を `&&` に（logical_binary、2 件） | `validTimestamp` が先に RFC3339 の書式を確かめるので解析は失敗せず、判定が変わらない |
| `internal/ticket` | `validTimestamp` | 接尾辞 `"Z"` を `""` に（string_literal） | `time.Parse` が UTC（`time.UTC`）を返すのは接尾辞が `Z` のときだけなので、先の UTC の判定で同じ結果になる（重ねた検査） |
