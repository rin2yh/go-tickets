import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { queryClient } from "../../../shared/lib/query";
import { ClerkIsland } from "./clerk-island";

const { authState, userState } = vi.hoisted(() => ({
  authState: vi.fn(),
  userState: vi.fn(),
}));

vi.mock("@clerk/react", () => ({
  ClerkProvider: ({ children }: { children: ReactNode }) => children,
  SignIn: () => <div>サインイン</div>,
  SignInButton: ({ children }: { children: ReactNode }) => children,
  UserButton: () => null,
  useAuth: authState,
  useUser: userState,
}));

vi.mock("../../../features/ticket-registration", () => ({
  MyRegistrations: () => <div>申込一覧</div>,
}));

function signIn() {
  authState.mockReturnValue({
    isLoaded: true,
    isSignedIn: true,
    userId: "user_1",
    getToken: vi.fn(async () => "token"),
  });
}

function stubProfile(profile: () => Response) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    if (input === "/api/auth/config") return Response.json({ publishableKey: "pk_test" });
    if (input === "/api/profile") return profile();
    throw new Error(`Unexpected request: ${input}`);
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

beforeEach(() => {
  window.history.replaceState({}, "", "/tickets");
  authState.mockReturnValue({
    isLoaded: true,
    isSignedIn: false,
    userId: null,
    getToken: vi.fn(async () => "token"),
  });
  userState.mockReturnValue({ user: null });
  stubProfile(() => Response.json({ name: "参加者" }));
  vi.spyOn(document, "addEventListener");
});

afterEach(() => {
  cleanup();
  queryClient.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("ClerkIsland", () => {
  it("一つのページ遷移購読で認証画面のルートを更新する", async () => {
    render(<ClerkIsland />);

    expect(await screen.findByText("サインイン")).toBeTruthy();
    const pageLoadSubscriptions = vi
      .mocked(document.addEventListener)
      .mock.calls.filter(([eventName]) => eventName === "astro:page-load");
    expect(pageLoadSubscriptions).toHaveLength(1);

    window.history.replaceState({}, "", "/events/42");
    document.dispatchEvent(new Event("astro:page-load"));
    expect(await screen.findByText("チケットの申し込みにはログインが必要です。")).toBeTruthy();
    expect(screen.getByRole("button", { name: "ログイン" })).toBeTruthy();
    expect(screen.queryByText("サインイン")).toBeNull();
  });

  it("認証設定の取得失敗は認証が要るページでだけ表示する", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 503 })),
    );

    render(<ClerkIsland />);

    expect(await screen.findByText("認証設定を取得できません (503)")).toBeTruthy();
    window.history.replaceState({}, "", "/");
    document.dispatchEvent(new Event("astro:page-load"));
    await waitFor(() => expect(screen.queryByText("認証設定を取得できません (503)")).toBeNull());
  });

  it("プロフィール取得失敗を名前未設定と扱わずエラー表示する", async () => {
    signIn();
    let profileRequests = 0;
    stubProfile(() =>
      profileRequests++ === 0
        ? new Response(null, { status: 503 })
        : Response.json({ name: "参加者" }),
    );

    render(<ClerkIsland />);

    expect(await screen.findByText("参加者情報を取得できません (503)")).toBeTruthy();
    expect(screen.queryByText("参加者名を設定")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "もう一度試す" }));
    expect(await screen.findByText("申込一覧")).toBeTruthy();
  });

  it("参加者名が未設定なら設定フォームを表示する", async () => {
    signIn();
    window.history.replaceState({}, "", "/events/42");
    stubProfile(() => Response.json({}));

    render(<ClerkIsland />);

    expect(await screen.findByRole("heading", { name: "参加者名を設定" })).toBeTruthy();
  });

  it("イベントページでは参加者名だけを表示し、申込一覧は出さない", async () => {
    signIn();
    window.history.replaceState({}, "", "/events/42");

    render(<ClerkIsland />);

    expect(await screen.findByText("参加者")).toBeTruthy();
    expect(screen.getByText("ログイン中")).toBeTruthy();
    expect(screen.queryByText("申込一覧")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "参加者名を変更" }));
    expect(screen.getByRole("heading", { name: "参加者名を設定" })).toBeTruthy();
  });

  it("ログイン時だけ申込一覧を表示し、ログアウト後はサインイン画面へ戻る", async () => {
    signIn();

    const view = render(<ClerkIsland />);
    expect(await screen.findByText("申込一覧")).toBeTruthy();

    authState.mockReturnValue({
      isLoaded: true,
      isSignedIn: false,
      userId: null,
      getToken: vi.fn(async () => null),
    });
    view.rerender(<ClerkIsland />);

    expect(screen.getByText("サインイン")).toBeTruthy();
    expect(screen.queryByText("申込一覧")).toBeNull();
  });
});
