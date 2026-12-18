---
paths:
  - "frontend/ui/**"
---

# frontend/ui の規約

- `src/components/alert.tsx` は shadcn の元の形から変えています。CLI（`pnpm run shadcn:add`）で上書きしないでください。元の形は 1 列目が幅 0 のグリッドで、アプリ側のように `<Alert>` へ文字を直接入れると、その幅 0 の列に入って 1 文字ずつ縦に並びます。
