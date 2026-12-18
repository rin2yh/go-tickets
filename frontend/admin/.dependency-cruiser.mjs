// Admin の FSD の依存の境界。許した依存（allowed）に当たらない依存はすべて違反にする。
// 層の向き: app（src の層の外）→ pages → widgets → features → entities → shared。
// 別の slice へは、その slice の index.ts だけを import してよい。同じ層の別の slice へは import しない。
const layer = "(pages|widgets|features|entities)/[^/]+";
const shared = "shared/[^/]+/[^/]+";
const publicApi = (...targets) => `^src/(${targets.join("|")})/index\\.ts$`;

/** @type {import("dependency-cruiser").IConfiguration} */
export default {
  allowed: [
    // src の外（設定のファイルなど）からの依存は検査しない。
    { from: { pathNot: "^src/" }, to: {} },
    // パッケージと Node の組み込みは境界の外。
    {
      from: {},
      to: { dependencyTypes: ["npm", "npm-dev", "npm-peer", "npm-optional", "npm-no-pkg", "core"] },
    },
    // ワークスペースの UI パッケージ（@go-tickets/ui）。symlink を辿って ../ui/src に解決される。
    { from: {}, to: { path: "^\\.\\./ui/src/" } },
    // 同じ slice の中。
    { from: { path: `^src/(${layer})/` }, to: { path: "^src/$1/" } },
    { from: { path: `^src/(${shared})/` }, to: { path: "^src/$1/" } },
    // app は app の中と、各層の index.ts へ。
    {
      from: { path: "^src/", pathNot: `^src/(${layer}|${shared}|test)/` },
      to: { path: "^src/", pathNot: `^src/(${layer}|${shared}|test)/` },
    },
    {
      from: { path: "^src/", pathNot: `^src/(${layer}|${shared}|test)/` },
      to: { path: publicApi(layer, shared) },
    },
    {
      from: { path: "^src/pages/" },
      to: { path: publicApi("(widgets|features|entities)/[^/]+", shared) },
    },
    {
      from: { path: "^src/widgets/" },
      to: { path: publicApi("(features|entities)/[^/]+", shared) },
    },
    { from: { path: "^src/features/" }, to: { path: publicApi("entities/[^/]+", shared) } },
    { from: { path: "^src/entities/" }, to: { path: publicApi(shared) } },
    // テスト: テストのファイルと src/test は src/test と routeTree.gen.ts へ。
    { from: { path: "(^src/test/|\\.test\\.tsx?$)" }, to: { path: "^src/test/" } },
    { from: { path: "(^src/test/|\\.test\\.tsx?$)" }, to: { path: "^src/routeTree\\.gen\\.ts$" } },
  ],
  allowedSeverity: "error",
  forbidden: [
    {
      name: "not-to-unresolvable",
      comment: "解決できない import（paths の誤りなど）は、境界を検査できないので落とす。",
      severity: "error",
      from: {},
      to: { couldNotResolve: true },
    },
  ],
  options: {
    // パッケージと、ワークスペースの外（../ui など）の中は辿らない。
    doNotFollow: { path: ["node_modules", "^\\.\\./"] },
    tsPreCompilationDeps: true,
    tsConfig: { fileName: "tsconfig.json" },
    enhancedResolveOptions: {
      exportsFields: ["exports"],
      conditionNames: ["import", "require", "node", "default", "types"],
      extensions: [".ts", ".tsx", ".js", ".mjs", ".cjs", ".json"],
    },
  },
};
