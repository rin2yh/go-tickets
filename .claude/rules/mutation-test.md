---
paths:
  - "backend/**/*.go"
  - ".gomuignore"
  - ".gomuaccepted"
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
  - Surviving mutants: 受け入れていない生き残った変異の短い説明と、何をすればよいか（テストを足す、または「生き残りの扱い」に従い `.gomuaccepted` に載せる。どちらも PR の head の blob へのリンク）。表は「場所（行へのリンク）・テストが落ちなかった書き換え（何を何にしたか）・その行のソース」。上位 10 件を見せ、残りは「ほか M 件」でたたむ。main より増えた分に 🆕 を付ける
  - 受け入れた生き残り（たたむ）: `.gomuaccepted` に当たった生き残りを、同じ形の表で
  - 一覧で当たらなかった行（たたむ）: `.gomuaccepted` の行のうち、PR で流したファイルのどの生き残りにも当たらなかったもの。行のソースが変わったら一覧を直し、殺せるようになったら一覧から消す
  - 末尾の注記: main の基準の日付と commit、timed out があればその件数と score への数え方、`Reported by gomu` と目印
- 書き換えの文は gomu の `original`・`mutated`・`type` から組み立て、行のソースは checkout した Go のファイルから読む（gomu v0.3.0 の報告には関数名も前後のソースも入らない）
- 数えるのは `backend/` の下の `.go` だけ。報告の路は gomu を流した checkout の絶対路なので、`GITHUB_WORKSPACE`（無ければリポジトリの根）を外す。手元で CI の artifact を読めるよう、GitHub の runner の根（`/home/runner/work/<repo>/<repo>`）も外す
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
2. 同等変異として受け入れ、`.gomuaccepted` に載せる
3. コードが要らないと分かれば、コードを消す

同等変異（振る舞いが変わらない、またはテストで確かめる値打ちがない）として受け入れてよいのは、次のようなもの。

- ログの文言・ログの呼び出しそのもの（`log.Printf` の文字列、呼び出しの削除）
- 利用者に返さないエラーの文言（`fmt.Errorf("…: %w", err)` の前置きの文字列）。利用者に返すエラーコード（`"ticket_types_required"` など）は受け入れない
- `Content-Type` など、ヘッダーの値を変えても既存のテストの範囲で振る舞いが変わらないもののうち、別の層（E2E など）で確かめているもの
- 結果に影響しない最適化（容量の指定、早期 return で同じ結果になるもの）

## 受け入れた生き残り

受け入れた生き残りは、リポジトリの根の `.gomuaccepted` に載せる。PR のコメントはこの一覧に当たった生き残りを分けてたたむ。

- 1 行が 1 つの受け入れで、形は `路 変異の種類 その行のソース`。路はリポジトリの根からの相対、変異の種類は gomu の `type`（`conditional_binary` など）、その行のソースは変異の入った行を前後の空白を除いて写したもの。空白の並びは 1 つの空白とみなす
- 行番号は変わるので使わない。同じ行・同じ種類の生き残りはまとめて当たる
- 理由は、当てる行の上に `#` で書く。パッケージ・関数・どの変異か・なぜ振る舞いが変わらないかを書く。同じ理由の行は 1 つの理由の下にまとめる
- 行のソースが変わると当たらなくなり、PR のコメントの「一覧で当たらなかった行」に出る。振る舞いが変わらないままか確かめて、一覧の行を直す
- 形の崩れた行（3 つに分けられない行）があると、`scripts/mutation-comment.sh` が失敗する
