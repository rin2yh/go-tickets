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
