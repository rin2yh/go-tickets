---
name: disk-cleanup
description: 手元のディスクを埋めないための片付けの手順。PR のマージを見届けたとき（その worktree を消す）、手元で gomu（mutation test）を流す前と流し終えたとき（対象を絞る・go clean -cache）に使う。
when_to_use: PR が MERGED になった、マージを確かめた、worktree を片付ける、gomu を流す、mise run mutation・mutation-changed を使う、変異テストを流し終えた、ディスクが満杯（ENOSPC）になった、と言うとき。
---

# ディスクの片付け

worktree と Go のビルドキャッシュが溜まると、ディスクが満杯（ENOSPC）になり、ほかの作業のコマンドまで失敗する。次の 3 つを守る。

## PR のマージを見届けたら worktree を消す

次の条件をすべて確かめてから、その PR の worktree を消す。

1. PR が MERGED である: `gh pr view <番号> --json state` の `state` が `MERGED`
2. 変更が残っていない: `git -C <worktree> status --porcelain` の出力が空
3. push していないコミットが無い: `git -C <worktree> rev-parse HEAD` が `gh pr view <番号> --json headRefOid` の `headRefOid` と同じ（マージ後に上流のブランチが消えていても確かめられる）

満たしたら `git worktree remove <worktree>` を流す。`--force` は付けない。条件を満たさない、または `remove` が断るときは消さずに、残っているものを確かめる。

## gomu は全体を手元で流さない

- 全体（`mise run mutation`）は 2000 を超える変異があり、ビルドキャッシュを大きく膨らませる。手元では流さない
- 手元では対象を絞る: 変えたファイルだけなら `mise run mutation-changed`、1 つのパッケージなら `backend/` で `go tool gomu run ./internal/<機能> --incremental=false --output json --fail-on-gate=false`
- 全体の結果が要るときは、CI の `.github/workflows/mutation.yml` を手動（workflow_dispatch、`gh workflow run mutation.yml`）で流し、artifact の `mutation-report-full` を読む

## gomu を流し終えたらキャッシュを消す

手元で gomu を流し終えたら、`go clean -cache` を流す（mise で入れた Go を使う: `mise exec -- go clean -cache`）。ビルドキャッシュは worktree をまたいで共有されるので、ほかの者が gomu・go test・go build・golangci-lint を流していないときに流す。

流す前に、`pgrep -lx 'go|gomu|golangci-lint'` で何も出ないことを確かめる。

- go test・go build・go tool（gomu の起動を含む）はプロセス名 `go`、gomu 本体は `gomu`、golangci-lint は `golangci-lint` で出る
- `pgrep -f` でコマンドラインを照らすと、`while pgrep -f 'gomu run' ...` のような待ちのループのシェルにも当たる。プロセス名で照らす `-x` を使う
