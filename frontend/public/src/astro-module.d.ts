// TypeScript 7 の tsc は .astro を読めないので、.ts から .astro を import する所のための型。
// 中身は問わない（.astro の frontmatter と props は astro check（TypeScript 6）が確かめる）。
declare module "*.astro" {
  const Component: (props: object) => object;
  export default Component;
}
