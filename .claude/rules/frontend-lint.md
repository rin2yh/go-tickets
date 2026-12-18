---
paths:
  - "frontend/**/.dependency-cruiser.*"
  - "frontend/**/.oxlintrc.json"
  - "frontend/oxlint.config.json"
  - "frontend/package.json"
  - "frontend/pnpm-workspace.yaml"
---

# フロントエンドの lint

- コードの規則は Oxlint（`frontend/oxlint.config.json` と各ワークスペースの `.oxlintrc.json`）で検査する。
- FSD の依存の境界は dependency-cruiser で検査する。設定は層が違うのでワークスペースごとに置く（`public/.dependency-cruiser.mjs`・`admin/.dependency-cruiser.mjs`）。各ワークスペースの `lint` スクリプトが Oxlint の後に `depcruise src` を走らせる。
- 境界の設定は、許す依存（`allowed`）を並べ、当たらない依存をすべて違反にする。新しい層や例外は `allowed` に足す。
- ESLint と ESLint のプラグインを足さない。`jsPlugins` にも入れない。ESLint の依存の木が増え、脆弱性の対応（`overrides` など）が要るため。境界の検査は dependency-cruiser、ほかの規則は Oxlint のルールで書く。
  - いまの `jsPlugins` の `oxlint-plugin-eslint` は ESLint の組み込みのルールを Oxlint で動かすもので、ESLint には依存しない。
- dependency-cruiser は TypeScript 7.0 を読めないので、`pnpm-workspace.yaml` の `packageExtensions` で TypeScript 6 を持たせている。Admin の TypeScript を 7.1 以降に上げたら外す。
