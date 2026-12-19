---
paths:
  - ".octocov.yml"
  - "frontend/*/vite*.config.ts"
  - "frontend/*/vitest.config.ts"
---

# カバレッジ

- 閾値は 80%。下げない。
- 数えないファイルは、理由とともに設定（`.octocov.yml` の `coverage.exclude` など）に書く。
- 数字のためだけのテストは書かない。テストは振る舞いを確かめる。
- admin の `coverage.ignoreNode` は React Compiler の出力の形（`$`・`_c`）に依存する。compiler の版上げの PR では、分岐の数が compiler を外したときとほぼ同じか（この設定を入れた時点で 564 対 563）を確かめる。
