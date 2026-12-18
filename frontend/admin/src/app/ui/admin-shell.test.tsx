// @vitest-environment jsdom
import { cleanup, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import type * as Clerk from "@clerk/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { routeTree } from "../../routeTree.gen";

// ログインの状態をテストごとに切り替える。
const auth = vi.hoisted(() => ({ isLoaded: true, isSignedIn: true }));

vi.mock("@clerk/react", async (importOriginal) => {
  const actual = await importOriginal<typeof Clerk>();
  return {
    ...actual,
    useAuth: () => ({ getToken: async () => "token", ...auth }),
    SignIn: () => <p>Clerk のログイン</p>,
    UserButton: () => null,
  };
});

afterEach(() => {
  cleanup();
  auth.isLoaded = true;
  auth.isSignedIn = true;
  vi.restoreAllMocks();
});

async function renderAt(path: string) {
  vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: [path] }),
  });
  await router.load();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}

describe("管理画面の枠", () => {
  it("ログイン状態の確認中は、確認中の表示だけを出す", async () => {
    auth.isLoaded = false;
    await renderAt("/");
    expect(await screen.findByText("ログイン状態を確認しています…")).toBeTruthy();
    expect(screen.queryByRole("navigation")).toBeNull();
    expect(screen.queryByText("管理概要")).toBeNull();
  });

  it("未ログインなら、ログインの画面だけを出す", async () => {
    auth.isSignedIn = false;
    await renderAt("/events");
    expect(await screen.findByText("Clerk のログイン")).toBeTruthy();
    expect(screen.queryByRole("navigation")).toBeNull();
  });

  it("ログイン済みなら、ナビゲーションと概要を出す", async () => {
    await renderAt("/");
    expect(await screen.findByRole("heading", { name: "管理概要" })).toBeTruthy();
    const nav = screen.getByRole("navigation", { name: "メインナビゲーション" });
    expect(within(nav).getByRole("link", { name: "概要" }).getAttribute("aria-current")).toBe(
      "page",
    );
    expect(within(nav).getByRole("link", { name: "イベント" }).getAttribute("href")).toBe(
      "/events",
    );
    expect(within(nav).getByRole("link", { name: "チェックイン" }).getAttribute("href")).toBe(
      "/check-in",
    );
    expect(screen.getByRole("link", { name: /イベント管理/ }).getAttribute("href")).toBe("/events");
    expect(screen.getByRole("link", { name: /チェックイン.*受付/ }).getAttribute("href")).toBe(
      "/check-in",
    );
  });
});
