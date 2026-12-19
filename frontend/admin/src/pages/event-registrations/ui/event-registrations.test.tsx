import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import type * as Clerk from "@clerk/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { routeTree } from "../../../routeTree.gen";
import { formatJST } from "../../../shared/lib/datetime";

const auth = vi.hoisted(() => ({ getToken: vi.fn(async () => "token") }));

vi.mock("@clerk/react", async (importOriginal) => {
  const actual = await importOriginal<typeof Clerk>();
  return {
    ...actual,
    useAuth: () => ({ getToken: auth.getToken, isLoaded: true, isSignedIn: true }),
    UserButton: () => null,
  };
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
  vi.restoreAllMocks();
});

it("keeps the registration capacity values when capacity is zero", async () => {
  vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  const event = {
    id: 42,
    name: "Go Conference",
    starts_at: null,
    publication_status: "draft",
    ticket_types: [],
  };
  const page = { items: [], total: 0, active: 0, cancelled: 0, capacity: 0 };
  const fetchMock = vi.fn((input: RequestInfo | URL) =>
    String(input).includes("/registrations?")
      ? Promise.resolve(Response.json(page))
      : Promise.resolve(Response.json(event)),
  );
  vi.stubGlobal("fetch", fetchMock);
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({
      initialEntries: ["/events/42/registrations?status=cancelled&ticket=all&page=1"],
    }),
  });
  await router.load();
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );

  const progress = await screen.findByRole("progressbar", { name: "参加者の申込状況" });
  expect(fetchMock.mock.calls.map(([input]) => String(input))).toEqual(
    expect.arrayContaining([
      expect.stringContaining("/registrations?status=cancelled&ticket=all&page=1"),
    ]),
  );
  expect(progress.firstElementChild?.getAttribute("style")).toContain("translateX(-100%)");
  expect(screen.getByText("0 / 0名")).toBeTruthy();

  const ticketFilter = screen.getByLabelText("チケット種別");
  expect(ticketFilter.tagName).toBe("SELECT");
  expect(ticketFilter).toHaveProperty("value", "all");
  const registrationTab = screen.getByRole("link", { name: "参加者" });
  expect(registrationTab.getAttribute("aria-current")).toBe("page");
  expect(registrationTab.getAttribute("href")).toContain(
    "/events/42/registrations?tab=basic&status=cancelled&ticket=all&page=1",
  );
  expect(screen.getByRole("link", { name: "基本情報" }).getAttribute("href")).toContain(
    "/events/42?tab=basic",
  );
});

const eventWithTickets = {
  id: 42,
  name: "Go Conference",
  starts_at: null,
  publication_status: "draft",
  ticket_types: [
    { id: 11, name: "General" },
    { id: 12, name: "VIP" },
  ],
};

// renderRegistrations は、申込の一覧の取得に pageFor の結果を返し、path の参加者の画面を描く。
async function renderRegistrations(path: string, pageFor: (url: string) => Response) {
  vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  const fetchMock = vi.fn(async (input: RequestInfo | URL) =>
    String(input).includes("/registrations?")
      ? pageFor(String(input))
      : Response.json(eventWithTickets),
  );
  vi.stubGlobal("fetch", fetchMock);
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: [path] }),
  });
  await router.load();
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { router, fetchMock };
}

const registrationUrls = (fetchMock: ReturnType<typeof vi.fn>) =>
  fetchMock.mock.calls
    .map(([input]) => String(input))
    .filter((url) => url.includes("/registrations?"));

describe("参加者の一覧", () => {
  it("行の名前・チケット・申込日時と、ページの範囲を出す", async () => {
    const page = {
      items: [
        {
          name: "Ada",
          ticket_type_id: 11,
          ticket_name: "General",
          created_at: "2026-11-01T00:00:00Z",
        },
        { name: "", ticket_type_id: 12, ticket_name: "VIP", created_at: "2026-11-01 00:00:00" },
        {
          name: "Bob",
          ticket_type_id: 11,
          ticket_name: "General",
          created_at: "2026-11-01T09:00:00+09:00",
        },
      ],
      total: 120,
      active: 3,
      cancelled: 0,
      capacity: 10,
    };
    await renderRegistrations("/events/42/registrations?status=active&ticket=all&page=2", () =>
      Response.json(page),
    );

    const rows = await screen.findAllByRole("row");
    const cells = rows.slice(1).map((row) =>
      within(row)
        .getAllByRole("cell")
        .map((cell) => cell.textContent),
    );
    // 申込日時は、Z・オフセットつき・タイムゾーンなし（D1 の CURRENT_TIMESTAMP の形。UTC として読む）のどれでも同じ時刻になる。
    const created = formatJST("2026-11-01T00:00:00Z", "medium");
    expect(cells).toEqual([
      ["Ada", "General", created],
      ["名前未設定", "VIP", created],
      ["Bob", "General", created],
    ]);
    expect(screen.getByText("51–100 / 120件")).toBeTruthy();
    expect(screen.getByText("2 / 3")).toBeTruthy();
  });

  it("ステータス・チケット種別・ページを変えると、条件を URL に移して取り直す", async () => {
    const page = { items: [], total: 120, active: 100, cancelled: 20, capacity: 200 };
    const { router, fetchMock } = await renderRegistrations(
      "/events/42/registrations?status=active&ticket=all&page=1",
      () => Response.json(page),
    );

    expect((await screen.findByRole("button", { name: "前へ" })).hasAttribute("disabled")).toBe(
      true,
    );
    expect(screen.getByRole("button", { name: "申込中 100" }).getAttribute("aria-pressed")).toBe(
      "true",
    );

    fireEvent.click(await screen.findByRole("button", { name: "次へ" }));
    await waitFor(() => expect(router.state.location.search).toMatchObject({ page: 2 }));

    fireEvent.click(await screen.findByRole("button", { name: "キャンセル済み 20" }));
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({ status: "cancelled", page: 1 }),
    );

    fireEvent.change(await screen.findByLabelText("チケット種別"), { target: { value: "12" } });
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        status: "cancelled",
        ticket: "12",
        page: 1,
      }),
    );

    fireEvent.click(await screen.findByRole("button", { name: "次へ" }));
    await waitFor(() => expect(router.state.location.search).toMatchObject({ page: 2 }));
    fireEvent.click(await screen.findByRole("button", { name: "次へ" }));
    await waitFor(() => expect(router.state.location.search).toMatchObject({ page: 3 }));
    await waitFor(async () =>
      expect((await screen.findByRole("button", { name: "次へ" })).hasAttribute("disabled")).toBe(
        true,
      ),
    );
    fireEvent.click(screen.getByRole("button", { name: "前へ" }));
    await waitFor(() => expect(router.state.location.search).toMatchObject({ page: 2 }));

    await waitFor(() =>
      expect(registrationUrls(fetchMock)).toEqual(
        expect.arrayContaining([
          expect.stringContaining("status=active&ticket=all&page=2"),
          expect.stringContaining("status=cancelled&ticket=all&page=1"),
          expect.stringContaining("status=cancelled&ticket=12&page=1"),
          expect.stringContaining("status=cancelled&ticket=12&page=3"),
        ]),
      ),
    );
  });

  it.each([
    ["1.5", 1],
    ["2.9", 2],
    ["0", 1],
    ["-3", 1],
    ["abc", 1],
  ])("URL の page=%s は、ページ %i として取る", async (raw, want) => {
    const page = { items: [], total: 120, active: 100, cancelled: 20, capacity: 200 };
    const { router, fetchMock } = await renderRegistrations(
      `/events/42/registrations?status=active&ticket=all&page=${raw}`,
      () => Response.json(page),
    );

    expect(router.state.location.search).toMatchObject({ page: want });
    await waitFor(() =>
      expect(registrationUrls(fetchMock)).toEqual([
        expect.stringContaining(`status=active&ticket=all&page=${want}`),
      ]),
    );
    expect(await screen.findByText(`${want} / 3`)).toBeTruthy();
  });

  it("一覧を取得できなければ、エラーを出す", async () => {
    await renderRegistrations(
      "/events/42/registrations?status=active&ticket=all&page=1",
      () => new Response(null, { status: 500 }),
    );
    expect((await screen.findByRole("alert")).textContent).toContain("参加者を読み込めません");
    expect(screen.queryByRole("table")).toBeNull();
  });
});
