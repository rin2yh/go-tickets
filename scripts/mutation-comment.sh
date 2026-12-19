#!/bin/sh
set -eu

# gomu の mutation-report.json から、PR のコメントの本文（Markdown）を標準出力に書く。
# 形は octocov のコメント（Code Metrics Report）にそろえる。
# 使い方: scripts/mutation-comment.sh <PR の報告> [main の報告]
#   PR の報告が無い・空のとき: GOMU_OUTCOME が failure なら失敗、そうでなければ「対象なし」を書く。
#   main の報告（週次の全体の実行の結果）があれば、PR で流したファイルだけを比べて差を出す。
#   生き残った変異の行のソースと、受け入れた生き残りの一覧（.gomuaccepted）は、リポジトリの根（この script の 1 つ上）から読む。
#   数えるのは backend/ の下の .go だけ。報告の路は gomu を流した checkout の絶対路なので、その根を外す。
#   根は GITHUB_WORKSPACE（無ければリポジトリの根）。CI の artifact を手元で読めるよう、GitHub の runner の根（/home/runner/work/<repo>/<repo>）も外す。
# 環境変数（どれも任意）:
#   REPO_URL       https://github.com/<owner>/<repo>
#   PR_NUMBER      PR の番号
#   HEAD_SHA       PR の head の commit（ファイルと決まりへのリンクに使う）
#   BASE_SHA       main の報告を作った commit
#   BASE_DATE      main の報告を作った日（YYYY-MM-DD）
#   RUN_URL        この実行のリンク
#   GOMU_OUTCOME   gomu の step の outcome（success・failure など）
#   MAX_SURVIVORS  生き残りを畳まずに見せる上限（既定 10）
#   GITHUB_WORKSPACE  報告を作った checkout の根（GitHub Actions が入れる）
# 決まりは .claude/rules/mutation-test.md の「PR のコメント」。

report="${1:-}"
base="${2:-}"
root=$(cd "$(dirname "$0")/.." && pwd)
workspace="${GITHUB_WORKSPACE:-$root}"
accepted="$root/.gomuaccepted"
marker='<!-- mutation-report -->'
footer="---
Reported by [gomu](https://github.com/sivchari/gomu)${RUN_URL:+ in [this run](${RUN_URL})}
${marker}"

if [ -z "$report" ] || [ ! -s "$report" ]; then
  printf '## Mutation Testing Report\n\n'
  if [ "${GOMU_OUTCOME:-}" = failure ]; then
    printf 'gomu が報告を書く前に失敗した。実行のログを見る。\n\n'
  else
    printf '対象なし（変異の対象になる Go のファイルを変えていない）。\n\n'
  fi
  printf '%s\n' "$footer"
  exit 0
fi

if [ -z "$base" ] || [ ! -s "$base" ]; then
  base=''
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# 報告の路は実行した場所の絶対路なので、checkout の根からの路にそろえ、backend/ の下の .go だけを残す。
rel='def rel: if startswith($ws + "/") then .[($ws | length) + 1:] else sub("^/home/runner/work/[^/]+/[^/]+/"; "") end;
  def ours: map(.mutant.filePath |= rel | select(.mutant.filePath | test("^backend/.+\\.go$")));'

# 生き残った変異のあるファイルのソースを、{路: [行]} にまとめる。
jq -r --arg ws "$workspace" "$rel"' .results // [] | ours | .[] | select(.status == "SURVIVED") | .mutant.filePath' "$report" | sort -u |
  while IFS= read -r f; do
    if [ -f "$root/$f" ]; then
      jq -Rs --arg f "$f" '{($f): split("\n")}' "$root/$f"
    fi
  done | jq -s 'add // {}' > "$tmp/sources.json"

if [ -f "$accepted" ]; then
  cp "$accepted" "$tmp/accepted.txt"
else
  : > "$tmp/accepted.txt"
fi

if [ -n "$base" ]; then
  cp "$base" "$tmp/base.json"
else
  echo null > "$tmp/base.json"
fi

jq -n -r \
  --arg footer "$footer" \
  --arg ws "$workspace" \
  --arg repo_url "${REPO_URL:-}" \
  --arg pr "${PR_NUMBER:-}" \
  --arg head_sha "${HEAD_SHA:-}" \
  --arg base_sha "${BASE_SHA:-}" \
  --arg base_date "${BASE_DATE:-}" \
  --arg run_url "${RUN_URL:-}" \
  --argjson max "${MAX_SURVIVORS:-10}" \
  --slurpfile current "$report" \
  --slurpfile base_report "$tmp/base.json" \
  --slurpfile sources "$tmp/sources.json" \
  --rawfile accepted_text "$tmp/accepted.txt" \
  "$rel"'
  def count($s): map(select(.status == $s)) | length;
  # score は gomu と同じく killed / (全体 - not viable)。timed out も殺せなかった側に数える。
  def stats:
    { total: length, killed: count("KILLED"), survived: count("SURVIVED"), timedOut: count("TIMED_OUT"),
      errors: count("ERROR"), notViable: count("NOT_VIABLE") }
    | .score = (if .total - .notViable > 0 then .killed * 100 / (.total - .notViable) else null end);
  def fixed: (. * 10 | round) as $n | "\($n / 10 | floor).\($n % 10)";
  def pct: if . == null then "-" else "\(fixed)%" end;
  def num: if . == null then "-" else tostring end;
  # 差。$unit は % など。
  def delta($b; $unit):
    if . == null or $b == null then "-"
    else (. - $b) as $d
      | if ($d * 10 | round) > 0 then "+\($d | fixed)\($unit)"
        elif ($d * 10 | round) < 0 then "-\(-$d | fixed)\($unit)"
        else "0.0\($unit)" end
    end;
  def idelta($b):
    if . == null or $b == null then "-"
    elif . - $b > 0 then "+\(. - $b)" else "\(. - $b)" end;
  # diff の行頭。よくなれば +、悪くなれば -。$higher は大きいほどよい指標か。
  def mark($b; $higher):
    if . == null or $b == null or . == $b then " "
    elif (. > $b) == $higher then "+" else "-" end;
  def spaces($n): [range(0; $n)] | map(" ") | join("");
  def dashes($n): [range(0; $n)] | map("-") | join("");
  def rpad($n): . + spaces($n - length);
  def lpad($n): spaces($n - length) + .;
  def short: .[0:7];
  def link($text; $url): if $url == "" then $text else "[\($text)](\($url))" end;
  # 表のセルに入れるコード。HTML の特殊文字と | を逃がし、長いものは切る。
  def code:
    gsub("[\r\n\t]+"; " ") | sub("^ +"; "")
    | if length > 80 then .[0:77] + "..." else . end
    | gsub("&"; "&amp;") | gsub("<"; "&lt;") | gsub(">"; "&gt;") | gsub("\\|"; "&#124;")
    | "<code>\(.)</code>";
  # どこをどう書き換えたらテストが落ちなかったか。
  def change:
    if .type == "branch_condition" or .type == "loop_condition" then "条件 \(.original | code) を常に \(.mutated | code) にした"
    elif .type == "empty_block" then "ブロックの中身を消した"
    elif .mutated == "<removed>" then "\(.original | code) を消した"
    elif .type == "error_nilify" then "返すエラー \(.original | code) を \(.mutated | code) にした"
    else "\(.original | code) を \(.mutated | code) にした" end;

  $current[0] as $cur_report
  | $base_report[0] as $base_raw
  | $sources[0] as $src
  | ($cur_report.results // [] | ours) as $cur
  | ($cur | map(.mutant.filePath) | unique) as $files
  | (if $base_raw == null then null
     else $base_raw.results // [] | ours
       | map(select(.mutant.filePath as $f | $files | index($f)))
     end) as $base
  | ($cur | stats) as $c
  | (if $base == null then null else $base | stats end) as $b
  | def key: [.mutant.filePath, .mutant.type, .mutant.original, .mutant.mutated] | tojson;
    # 行番号は main と PR でずれるので、ファイル・種類・書き換えの組で数えて、main より多い分を新しいとみなす。
    (if $base == null then {}
     else $base | map(select(.status == "SURVIVED")) | group_by(key) | map({key: (.[0] | key), value: length}) | from_entries
     end) as $base_counts
  | ($cur | map(select(.status == "SURVIVED")) | sort_by(.mutant.filePath, .mutant.line, .mutant.column)
     | group_by(key)
     | map(($base_counts[.[0] | key] // 0) as $n | to_entries | map(.value + {new: ($base != null and .key >= $n)}))
     | add // []
     | sort_by((if .new then 0 else 1 end), .mutant.filePath, .mutant.line, .mutant.column)) as $survivors
  | ($survivors | map(select(.new)) | length) as $new_count
  | (if $base == null then null else ($b.survived - ($c.survived - $new_count)) end) as $gone_count
  # 受け入れた生き残り（.gomuaccepted）。1 行が「路 変異の種類 その行のソース」で、空白の並びは 1 つの空白とみなす。
  | def norm: gsub("\\s+"; " ") | sub("^ "; "") | sub(" $"; "");
    def raw_line: ($src[.mutant.filePath] // [])[.mutant.line - 1] // "";
    def akey: [.mutant.filePath, .mutant.type, (raw_line | norm)] | tojson;
    ($accepted_text | split("\n") | to_entries
     | map(.value |= norm | select(.value != "" and (.value | startswith("#") | not)))
     | map(.key as $i | .value
         | capture("^(?<path>\\S+) (?<type>\\S+) (?<line>.+)$")
           // error(".gomuaccepted の \($i + 1) 行目が「路 変異の種類 その行のソース」の形でない: \(.)"))) as $entries
  | ($entries | map({key: ([.path, .type, .line] | tojson), value: true}) | from_entries) as $accepted_keys
  | ($survivors | map(select(akey as $k | $accepted_keys[$k] | not))) as $open
  | ($survivors | map(select(akey as $k | $accepted_keys[$k]))) as $accepted
  | ($survivors | map(akey)) as $survivor_keys
  # PR で流したファイルの行なのに、どの生き残りにも当たらない一覧の行（行が変わったか、殺せるようになった）。
  | ($entries | map(select(.path as $p | $files | index($p)))
     | map(select(([.path, .type, .line] | tojson) as $k | $survivor_keys | index($k) | not))) as $stale
  | ($repo_url | if . == "" then "" else . end) as $r
  | (if $base_sha == "" then "main" else "main (\($base_sha | short))" end) as $main_label
  | (if $pr == "" then "PR" else "#\($pr)" end
     + (if $head_sha == "" then "" else " (\($head_sha | short))" end)) as $pr_label
  | (if $r == "" then $main_label
     else "[main](\($r)/tree/main)" + (if $base_sha == "" then "" else " ([\($base_sha | short)](\($r)/commit/\($base_sha)))" end)
     end) as $main_head
  | (if $r == "" or $pr == "" then $pr_label
     else "[#\($pr)](\($r)/pull/\($pr))" + (if $head_sha == "" then "" else " ([\($head_sha | short)](\($r)/commit/\($head_sha)))" end)
     end) as $pr_head
  | (if $r == "" or $head_sha == "" then "" else "\($r)/blob/\($head_sha)" end) as $blob
  | (if $blob == "" then ".claude/rules/mutation-test.md" else "\($blob)/.claude/rules/mutation-test.md" end) as $rules
  | (if $blob == "" then ".gomuaccepted" else "\($blob)/.gomuaccepted" end) as $accepted_url
  | def file_link: . as $f | link($f; if $blob == "" then "" else "\($blob)/\($f)" end);
    def line_link: "\(.mutant.filePath | split("/") | last):\(.mutant.line)" as $t
      | link($t; if $blob == "" then "" else "\($blob)/\(.mutant.filePath)#L\(.mutant.line)" end);
    def source: raw_line | if . == "" then "" else code end;
    def row: "| \(line_link)\(if .new then " 🆕" else "" end) | \(.mutant | change) | \(source) |";
    # 詳しい表（octocov の diff の枠）。
    [ ["Mutation Score", ($b.score | pct), ($c.score | pct), ($c.score | delta($b.score; "%")), ($c.score | mark($b.score; true))],
      ["  Files", ($b | if . == null then null else ($files | length) end | num), ($files | length | tostring), "-", " "],
      ["  Mutants", ($b.total | num), ($c.total | tostring), ($c.total | idelta($b.total)), " "],
      ["  Killed", ($b.killed | num), ($c.killed | tostring), ($c.killed | idelta($b.killed)), ($c.killed | mark($b.killed; true))],
      ["  Survived", ($b.survived | num), ($c.survived | tostring), ($c.survived | idelta($b.survived)), ($c.survived | mark($b.survived; false))],
      ["  Timed out", ($b.timedOut | num), ($c.timedOut | tostring), ($c.timedOut | idelta($b.timedOut)), ($c.timedOut | mark($b.timedOut; false))],
      ["  Not viable", ($b.notViable | num), ($c.notViable | tostring), ($c.notViable | idelta($b.notViable)), " "]
    ]
    + (if $c.errors > 0 then [["  Errors", ($b.errors | num), ($c.errors | tostring), ($c.errors | idelta($b.errors)), " "]] else [] end)
    | . as $rows
    | [ ([""] + $rows | map(if type == "array" then .[0] else . end) | map(length) | max),
        ([$main_label] + ($rows | map(.[1])) | map(length) | max),
        ([$pr_label] + ($rows | map(.[2])) | map(length) | max),
        (["+/-"] + ($rows | map(.[3])) | map(length) | max) ] as $w
    | [
        "## Mutation Testing Report",
        "|  | \($main_head) | \($pr_head) | +/- |",
        "|---|---:|---:|---:|",
        "| **Mutation Score** | \($b.score | pct) | \(link($c.score | pct; $run_url)) | \($c.score | delta($b.score; "%")) |",
        "| **Survived** | \($b.survived | num) | \($c.survived) | \($c.survived | idelta($b.survived)) |",
        "",
        "<details>",
        "",
        "<summary>Details</summary>",
        "",
        "``` diff",
        "  | \("" | rpad($w[0])) | \($main_label | rpad($w[1])) | \($pr_label | rpad($w[2])) | \("+/-" | rpad($w[3])) |",
        "  |\($w | map(dashes(. + 2)) | join("|"))|",
        ($rows[] | "\(.[4]) | \(.[0] | rpad($w[0])) | \(.[1] | lpad($w[1])) | \(.[2] | lpad($w[2])) | \(.[3] | lpad($w[3])) |"),
        "```",
        "",
        "</details>",
        "",
        "### Mutation score of files in pull request scope (\($b.score | pct) → \($c.score | pct))",
        "",
        "| Files | Mutation Score | +/- | Survived |",
        "|---|---:|---:|---:|",
        ($files[] as $f
          | ($cur | map(select(.mutant.filePath == $f)) | stats) as $fc
          | (if $base == null then null
             else $base | map(select(.mutant.filePath == $f)) | if length == 0 then null else stats end
             end) as $fb
          | "| \($f | file_link) | \($fc.score | pct) | \($fc.score | delta($fb.score; "%")) | \($fc.survived)\(if $fb == null then "" else " (\($fc.survived | idelta($fb.survived)))" end) |"),
        "",
        (if ($survivors | length) == 0 then empty
         else
           "### Surviving mutants (\($open | length)\(if $base == null then "" else ", 🆕 \($open | map(select(.new)) | length), gone \($gone_count)" end)\(if ($accepted | length) > 0 then ", accepted \($accepted | length)" else "" end))",
           "",
           (if ($open | length) == 0 then
              "受け入れていない生き残りは無い。"
            else
              "コードをわざと書き換えてもテストが落ちなかった箇所。その振る舞いを確かめるテストが無いか弱い。書き換えで結果が変わる入力のテストを足す。振る舞いが変わらない変異（ログの文言など）なら、[決まり](\($rules)#生き残りの扱い)に従い[受け入れた生き残り](\($accepted_url))に理由とともに載せる。",
              "",
              "| 場所 | テストが落ちなかった書き換え | その行 |",
              "|---|---|---|",
              ($open[0:$max][] | row),
              (if ($open | length) > $max then
                 "",
                 "<details>",
                 "",
                 "<summary>ほか \(($open | length) - $max) 件</summary>",
                 "",
                 "| 場所 | テストが落ちなかった書き換え | その行 |",
                 "|---|---|---|",
                 ($open[$max:][] | row),
                 "",
                 "</details>"
               else empty end)
            end),
           (if ($accepted | length) == 0 then empty
            else
              "",
              "<details>",
              "",
              "<summary>受け入れた生き残り \($accepted | length) 件</summary>",
              "",
              "[受け入れた生き残り](\($accepted_url))に、振る舞いが変わらない変異として理由とともに載せたもの。",
              "",
              "| 場所 | テストが落ちなかった書き換え | その行 |",
              "|---|---|---|",
              ($accepted[] | row),
              "",
              "</details>"
            end),
           ""
         end),
        (if ($stale | length) == 0 then empty
         else
           "<details>",
           "",
           "<summary>受け入れた生き残りの一覧で当たらなかった行 \($stale | length) 件</summary>",
           "",
           "[受け入れた生き残り](\($accepted_url))の行のうち、PR で流したファイルのどの生き残りにも当たらなかったもの。行のソースが変わったなら一覧の行を直し、テストで殺せるようになったなら一覧から消す。",
           "",
           "| ファイル | 変異の種類 | その行 |",
           "|---|---|---|",
           ($stale[] | "| \(.path | file_link) | \(.type) | \(.line | code) |"),
           "",
           "</details>",
           ""
         end),
        (if $base == null then "main の基準（週次の全体の実行の結果）が取れないので、差は出さない。"
         else "main は最新の全体の実行（\(if $base_date == "" then "" else "\($base_date)、" end)\(if $base_sha == "" then "commit 不明" else $base_sha | short end)）の結果で、PR で流したファイルだけを比べる（最大 1 週間古い）。🆕 はファイル・種類・書き換えの組で main より増えた分（目安）。" end),
        (if $c.timedOut > 0 then "Timed out の \($c.timedOut) 件は、gomu と同じく殺せなかった側に数えて score を出す。CI は手元より遅いので、手元では殺せる変異がここに入り、score が手元より低く出ることがある。" else empty end),
        "",
        $footer
      ]
    | .[]'
