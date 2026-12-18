import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";
import babel from "@rolldown/plugin-babel";
import reactCompiler from "babel-plugin-react-compiler";
import { tailwindcss } from "@go-tickets/ui/vite";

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
    coverage: {
      enabled: true,
      include: ["src/**/*.{ts,tsx}"],
      thresholds: {
        statements: 60,
        branches: 60,
        functions: 60,
        lines: 60,
      },
      reporter: ["text", "json-summary", "json"],
      reportOnFailure: true,
      reportsDirectory: "../coverage/admin",
    },
  },
});
