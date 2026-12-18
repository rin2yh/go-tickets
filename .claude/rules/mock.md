---
paths:
  - "backend/**/*.go"
---

# Go のテストのモック

- interface のモックは手で書かず、[mimic](https://github.com/sivchari/mimic)（`backend/go.mod` の tool。版は go.mod で決め、go.sum で検証する）で生成する。
- 生成物は interface と同じディレクトリの外部テストパッケージ（`package <pkg>_test`）の `mock_gen_test.go` に置き、commit する。
- `go:generate` の指示子は interface の定義の直前に置く。

  ```go
  //go:generate sh -c "go tool mimic gen -pkg checkin_test . Query Command > mock_gen_test.go"
  ```

- mimic v0.1.1 は `-o` で interface と同じディレクトリに出すと、`-pkg <pkg>_test` を付けても出力先を元のパッケージと見なし、`checkin.Page` などの修飾を落としてコンパイルできなくなる。そのため `-o` を使わず、標準出力をリダイレクトする（`go generate` はシェルを通さないので `sh -c` を使う）。mimic の版を上げるときに、この回避が要るかを見直す。
- interface のメソッドの引数には名前を付ける。名前がないと、生成物の呼び出しの記録が `ContextMoqParam`・`N1` のような名前になる。
- 生成し直すには `mise run generate-go`（`backend` で `go generate ./...`）。CI は `go generate ./...` のあと `git status --porcelain` が空かどうかで、生成物が古くないか・commit し忘れた生成物がないかを確かめる。
