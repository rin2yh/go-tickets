import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";
import babel from "@rolldown/plugin-babel";
import reactCompiler from "babel-plugin-react-compiler";
import { tailwindcss } from "@go-tickets/ui/vite";
import type { CoverageV8Options } from "vitest/node";

type AstNode = Parameters<NonNullable<CoverageV8Options["ignoreNode"]>>[0];

// React Compiler のキャッシュ `$[0]` を読み書きする式かどうか。
function isMemoCacheSlot(node: AstNode): boolean {
  return (
    node.type === "MemberExpression" &&
    node.computed &&
    node.object.type === "Identifier" &&
    node.object.name === "$" &&
    node.property.type === "Literal" &&
    typeof node.property.value === "number"
  );
}

// キャッシュを確かめる条件（`$[0] !== x`、`$[0] === Symbol.for(...)`、それらの `||`）かどうか。
function isMemoCacheCheck(node: AstNode): boolean {
  if (node.type === "LogicalExpression") {
    return isMemoCacheCheck(node.left) && isMemoCacheCheck(node.right);
  }
  return (
    node.type === "BinaryExpression" && (isMemoCacheSlot(node.left) || isMemoCacheSlot(node.right))
  );
}

// キャッシュの出し入れ（`$[0] = x`、`t0 = $[1]`）かどうか。
function isMemoCacheAssignment(node: AstNode): boolean {
  return (
    node.type === "ExpressionStatement" &&
    node.expression.type === "AssignmentExpression" &&
    (isMemoCacheSlot(node.expression.left) || isMemoCacheSlot(node.expression.right))
  );
}

// キャッシュの用意（`const $ = _c(3)`）かどうか。
function isMemoCacheDeclaration(node: AstNode): boolean {
  if (node.type !== "VariableDeclaration" || node.declarations.length !== 1) {
    return false;
  }
  const [{ id, init }] = node.declarations;
  return (
    id.type === "Identifier" &&
    id.name === "$" &&
    init?.type === "CallExpression" &&
    init.callee.type === "Identifier" &&
    init.callee.name === "_c"
  );
}

// Vitest の文書は、React Compiler などが生成したコードを数えない手として ignoreNode を挙げている。
// キャッシュの分岐と出し入れだけを外し、その中の手書きのコードは数えたままにする。
function ignoreMemoCache(node: AstNode, type: "function" | "statement" | "branch"): boolean {
  if (type === "branch") {
    return node.type === "IfStatement" ? isMemoCacheCheck(node.test) : isMemoCacheCheck(node);
  }
  return type === "statement" && (isMemoCacheAssignment(node) || isMemoCacheDeclaration(node));
}

export default defineConfig({
  base: "/",
  plugins: [
    // テストでは分割しない。分割すると、ルートの画面を最初に開いたテストの中で遅延 import と変換が走り、
    // 高負荷のときにそのテストだけ 5 秒の時間切れになる。分割しなければファイルの読み込み時に済む。
    tanstackRouter({ target: "react", autoCodeSplitting: !process.env.VITEST }),
    tailwindcss(),
    react(),
    babel({
      include: /\.[jt]sx?$/,
      plugins: [[reactCompiler, { target: "19" }]],
    }),
  ],
  build: { outDir: "../../backend/build/admin-assets", emptyOutDir: true },
  test: {
    environment: "jsdom",
    coverage: {
      enabled: true,
      include: ["src/**/*.{ts,tsx}"],
      exclude: [
        // 起動の配線（設定の取得と描画先）だけで、振る舞いは各画面のテストと E2E で確かめる。
        "src/main.tsx",
        // TanStack Router が生成するルートの一覧。
        "src/routeTree.gen.ts",
      ],
      ignoreNode: ignoreMemoCache,
      thresholds: {
        statements: 80,
        branches: 80,
        functions: 80,
        lines: 80,
      },
      reporter: ["text", "json-summary", "json"],
      reportOnFailure: true,
      reportsDirectory: "../coverage/admin",
    },
  },
});
