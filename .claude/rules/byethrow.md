---
paths:
  - "frontend/**/*.{ts,tsx}"
---

# frontend の byethrow 規約

以下は `frontend/` 配下の `.ts` と `.tsx` を編集するときだけ適用します。

- 例外を `Result` に変換する境界には `Result.try` を使い、依存する処理は `Result.pipe` と `Result.andThen` でつなぎます。途中で値を取り出して失敗判定を繰り返すより、失敗の伝播を保ちやすくなります。
- 成功値の変換には `Result.map`、失敗から回復または失敗を置き換える処理には `Result.orElse` を使います。`Result.isFailure` は Query 関数など、呼び出し先の規約に合わせて `Result` を例外や別の戻り値へ変換する境界で使います。
- HTTP ステータスや業務条件は `andThen` 内で明示的に分岐し、条件に合わない場合は `Result.fail` を返します。解析や検証の順序は既存の振る舞いを保ちます。たとえば非成功レスポンスでは、本文の解析失敗より HTTP エラーを優先する場合があります。
- `Result.try` の `catch` では、元の値を `cause` に残して `Error` を返します。既存の `Error` の文言が利用者向けでない（`fetch` の `TypeError`、JSON の `SyntaxError` など）ときは、利用者向けの文言の `Error`（通信の失敗は各アプリの `shared/lib/network` の `NetworkError`）で包みます。元の診断情報を残しつつ、画面にはブラウザの英語の文言を出さずに済みます。
- 合成で条件や副作用が見えにくくなる場合は、意図が読み取れる明示的な分岐を残します。
