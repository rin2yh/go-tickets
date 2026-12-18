---
paths:
  - "backend/**/*.go"
  - ".gomuignore"
---

# 変異テスト（gomu）のルール

backend の本番のコードに変異を入れ、テストが落ちるか（変異を殺せるか）を見る。道具は `go tool gomu`（`backend/go.mod` の tool）。

## 対象

- 対象は `backend/internal/` と `backend/x/` の本番のコード。除外はリポジトリの根の `.gomuignore` に理由とともに書く
- gomu は対象のパスの直下に `.git` が無いと差分を取れず全体を流すので、タスクと CI はリポジトリの根を対象にする
- `_test.go` は変異の対象にならない

## 走らせ方

- 手元で全体: `mise run mutation`。変えたファイルだけ: `mise run mutation-changed`（基準は `BASE_SHA`、無ければ `origin/main` との分岐点）
- 報告の形式は `GOMU_OUTPUT` で選ぶ（`console`・`json`・`html`。既定は `console`）。例: `GOMU_OUTPUT=html mise run mutation-changed`
- 報告（`mutation-report.*`）と履歴（`.gomu_history.json`）は実行した `backend/` にでき、Git では無視する
- `mutation-report.json` の件数は `statistics`（`killed`・`survived`・`notViable`・`mutationScore`）を読む。v0.3.0 では最上位の `killedMutants` が 0 のままになる
- 全体は 2000 を超える変異があり、手元で 30〜40 分かかる。ふだんは `mutation-changed` を使う

## CI

- `.github/workflows/mutation.yml` が走らせる。必須チェックではない
- PR: backend を変えた PR で、変えたファイルだけを流す。score が低くても、gomu が失敗しても PR は落とさない。`mutation-report.json` を artifact（`mutation-report-changed`）に残す
- 週次（月曜 03:17 JST）と手動（workflow_dispatch）: 全体を流し、`mutation-report.json` を artifact（`mutation-report-full`）に残す
- 閾値は置かない。score は週次の結果で推移を見る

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
| `internal/profile` | `Store.Name` | `metadata == nil` の分岐の削除・`metadata = map[string]any{}` の削除 | nil の map から読むと空を返すので、名前は同じく空になる |
| `internal/profile` | `Store.Name` | `name != ""` → `name > ""`、`name == ""` → `<`・`<=` | 文字列で `< ""` は成り立たないので同じ結果 |
| `internal/profile` | `Store.Name` | 古い名前を trim したあとの `name == ""` の分岐（条件の置き換え・削除・`return "", nil` の `""` の置き換え） | `participant_profiles.name` の CHECK 制約（`length(trim(name)) > 0`）で、空白だけの名前は D1 に入らず到達しない |
| `internal/profile` | `Store.Name`・`Store.Save` | `json.Marshal(map[string]string…)` の `err != nil` の分岐（条件の置き換え・削除・`return err` → `return nil`・`""` の置き換え） | 文字列の map の Marshal は失敗しないので到達しない |
| `internal/profile` | `Handler.Save` | 入力の `json:"name"` タグの削除 | タグが無くても大文字小文字を区別せずフィールド名で一致するので、同じ入力を受ける |
| `internal/profile` | `Handler.Save` | `name == ""` → `name <= ""` | 文字列で `< ""` は成り立たないので同じ結果 |
