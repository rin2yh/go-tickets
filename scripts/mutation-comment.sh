#!/bin/sh
set -eu

# gomu の mutation-report.json から、PR のコメントの本文（Markdown）を標準出力に書く。
# 使い方: scripts/mutation-comment.sh <PR の報告> [main の報告]
#   PR の報告が無い・空のとき: GOMU_OUTCOME が failure なら失敗、そうでなければ「対象なし」を書く。
#   main の報告（週次の全体の実行の結果）があれば、PR で流したファイルだけを比べて差を出す。
# 環境変数（どれも任意）:
#   BASE_LABEL     main の報告の出どころ（例: 2026-12-14 の週次の実行（abc1234））
#   RUN_URL        この実行のリンク
#   GOMU_OUTCOME   gomu の step の outcome（success・failure など）
#   MAX_SURVIVORS  生き残りの表に載せる上限（既定 20）
# 決まりは .claude/rules/mutation-test.md の「PR のコメント」。

report="${1:-}"
base="${2:-}"
marker='<!-- mutation-report -->'

run_link=''
if [ -n "${RUN_URL:-}" ]; then
  run_link=" [実行のログ](${RUN_URL})"
fi

if [ -z "$report" ] || [ ! -s "$report" ]; then
  printf '%s\n## 変異テスト（gomu）\n\n' "$marker"
  if [ "${GOMU_OUTCOME:-}" = failure ]; then
    printf 'gomu が報告を書く前に失敗した。%s\n' "$run_link"
  else
    printf '対象なし（変異の対象になる Go のファイルを変えていない）。\n'
  fi
  exit 0
fi

if [ -z "$base" ] || [ ! -s "$base" ]; then
  base=''
fi

if [ -n "$base" ]; then
  base_json=$(cat "$base")
else
  base_json=null
fi

printf '%s' "$base_json" | jq -r \
  --arg marker "$marker" \
  --arg base_label "${BASE_LABEL:-main}" \
  --arg run_link "$run_link" \
  --argjson max "${MAX_SURVIVORS:-20}" \
  --slurpfile current "$report" '
  # 報告の路は実行した場所の絶対路なので、backend/ からの路にそろえる。
  def rel: sub("^.*?/backend/"; "backend/");
  def count($s): map(select(.status == $s)) | length;
  # score は gomu と同じく killed / (全体 - not viable)。
  def stats:
    { total: length, killed: count("KILLED"), survived: count("SURVIVED"),
      notViable: count("NOT_VIABLE"), other: (count("TIMED_OUT") + count("ERROR")) }
    | .score = (if .total - .notViable > 0 then .killed * 100 / (.total - .notViable) else null end);
  def fixed: (. * 10 | round) as $n | "\($n / 10 | floor).\($n % 10)";
  def pct: if . == null then "-" else "\(fixed)%" end;
  def delta($b):
    if . == null or $b == null then "-"
    else (. - $b) as $d
      | if ($d * 10 | round) > 0 then "+\($d | fixed)"
        elif ($d * 10 | round) < 0 then "-\(-$d | fixed)"
        else "±0.0" end
    end;
  # 表のセルに入れるコード。HTML の特殊文字と | を逃がし、長いものは切る。
  def cell:
    gsub("[\r\n\t]+"; " ")
    | if length > 60 then .[0:57] + "..." else . end
    | gsub("&"; "&amp;") | gsub("<"; "&lt;") | gsub(">"; "&gt;") | gsub("\\|"; "&#124;")
    | "<code>\(.)</code>";

  . as $base_report
  | ($current[0].results // [] | map(.mutant.filePath |= rel)) as $cur
  | ($cur | map(.mutant.filePath) | unique) as $files
  | (if $base_report == null then null
     else $base_report.results // [] | map(.mutant.filePath |= rel)
       | map(select(.mutant.filePath as $f | $files | index($f)))
     end) as $base
  | ($cur | stats) as $c
  | (if $base == null then null else $base | stats end) as $b
  | ($cur | map(select(.status == "SURVIVED")) | sort_by(.mutant.filePath, .mutant.line, .mutant.column)) as $survivors
  | [
      $marker,
      "## 変異テスト（gomu）",
      "",
      "PR で変えた \($files | length) 個のファイルだけを流した結果。\($run_link)",
      "",
      (if $b == null then "main の基準（週次の全体の実行の結果）が取れないので、差は出さない。"
       else "差は main の基準（\($base_label)）の同じファイルとの比べ。" end),
      "",
      "| | main | PR | +/- |",
      "|---|---:|---:|---:|",
      "| **Score** | \($b.score | pct) | \($c.score | pct) | \($c.score | delta($b.score)) |",
      "| Killed | \($b.killed // "-") | \($c.killed) | |",
      "| Survived | \($b.survived // "-") | \($c.survived) | |",
      "| Not viable | \($b.notViable // "-") | \($c.notViable) | |",
      (if $c.other > 0 then "| Timed out・Error | \($b.other // "-") | \($c.other) | |" else empty end),
      "",
      "<details open><summary>ファイルごと</summary>",
      "",
      "| ファイル | main | PR | +/- | Survived |",
      "|---|---:|---:|---:|---:|",
      ($files[] as $f
        | ($cur | map(select(.mutant.filePath == $f)) | stats) as $fc
        | (if $base == null then null
           else $base | map(select(.mutant.filePath == $f))
             | if length == 0 then null else stats end
           end) as $fb
        | "| `\($f)` | \($fb.score | pct) | \($fc.score | pct) | \($fc.score | delta($fb.score)) | \($fc.survived) |"),
      "",
      "</details>",
      "",
      (if ($survivors | length) == 0 then "生き残った変異はない。"
       else
         "### 生き残った変異（\($survivors | length) 件）",
         "",
         "| ファイル | 行 | 種類 | 変異 |",
         "|---|---:|---|---|",
         ($survivors[0:$max][]
           | .mutant
           | "| `\(.filePath)` | \(.line) | \(.type) | \(.original | cell) → \(.mutated | cell) |"),
         (if ($survivors | length) > $max
          then "", "ほか \(($survivors | length) - $max) 件。全件は artifact `mutation-report-changed` の `mutation-report.json`。"
          else empty end),
         "",
         "片付け方（テストを足す・同等変異として表に載せる・コードを消す）は `.claude/rules/mutation-test.md`。"
       end)
    ]
  | .[]'
