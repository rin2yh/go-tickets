import tailwindcssPlugin from "@tailwindcss/vite";

// アプリ（admin・public）が @tailwindcss/vite に直接依存せず、ui と同じ版の Tailwind を使うための入口。
export function tailwindcss() {
  return tailwindcssPlugin();
}
