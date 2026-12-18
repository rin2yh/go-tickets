---
paths:
  - "frontend/public/package.json"
  - "frontend/public/tsconfig*.json"
  - "frontend/public/src/astro-module.d.ts"
  - "frontend/pnpm-workspace.yaml"
  - "renovate.json"
---

# public の TypeScript の版

- `@astrojs/check` は TypeScript 7 に対応していない（peer が `^5 || ^6`、内部で `require.resolve("typescript")` を使う）。そのため public は TypeScript を 2 つ入れる。
  - `typescript`（6 系）: astro check 用。`.astro` だけを `tsconfig.astro-check.json` に絞って検査する。
  - `typescript-7`（`npm:typescript@7.x` の別名）: `.ts`・`.tsx` を `tsc --noEmit` で検査する。tsc の bin が 2 つの版でぶつかるので、`node ./node_modules/typescript-7/bin/tsc` とパスを明示する。
- TypeScript 7 の tsc は `.astro` を読めないので、`.ts` から `.astro` を import する所のために `src/astro-module.d.ts` で `declare module "*.astro"` を置いている。
- `typescript` を 7 にして pnpm の overrides で astro check 側だけ 6 に戻す形は使えない。peer は親（public）から解決されるので、astro check が 7 に結ばれて落ちる。
- Renovate は TypeScript の更新を 1 つの組（`groupName: typescript`）にし、public の `typescript` は `<7` に留める。
- 戻し方: astro check が TypeScript 7 に対応したら、`typescript-7` の別名・`tsconfig.astro-check.json`・`src/astro-module.d.ts`・renovate.json の `<7` の規則を外し、`typescript` を 7 にして typecheck を `astro-check && tsc --noEmit`（または `astro-check` だけ）に戻す。
