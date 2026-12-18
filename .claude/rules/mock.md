---
paths:
  - "backend/**/*.go"
---

# Go のテストのモック

- interface のモックは手で書かず、[mimic](https://github.com/sivchari/mimic)（`backend/go.mod` の tool。版は go.mod で決め、go.sum で検証する）で生成する。
- 生成物は interface と同じパッケージ（`package <pkg>`）の `mock_gen_test.go` に置き、commit する。`_test.go` なので本番のビルドには入らない。
- `go:generate` の指示子は interface の定義の直前に置き、`-o mock_gen_test.go` で出す。`-pkg` は付けない（出力先のディレクトリのパッケージ名になる）。

  ```go
  //go:generate go tool mimic gen -o mock_gen_test.go . Query Command
  ```

- 同じディレクトリの外部テスト（`package <pkg>_test`）からは `<pkg>.QueryMock` のように使う。`_test.go` のファイルなので、ほかのパッケージのテストからは使えない。
- 生成物を新しく commit するときは、`.gitattributes` に `linguist-generated=true` を足す（`backend/**/mock_gen_test.go` は足してある）。
- interface のメソッドの引数には名前を付ける。名前がないと、生成物の呼び出しの記録が `ContextMoqParam`・`N1` のような名前になる。
- 生成し直すには `mise run generate-go`（`backend` で `go generate ./...`）。CI は `go generate ./...` のあと `git status --porcelain` が空かどうかで、生成物が古くないか・commit し忘れた生成物がないかを確かめる。
