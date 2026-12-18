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
