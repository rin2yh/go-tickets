import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { type PublicTicketType, publicEventQueryOptions } from "../../../entities/event";
import { participantNameKey } from "../../../entities/participant";
import type { AuthProviderStatus } from "../../../shared/lib/auth";
import { TicketRowAction } from "./ticket-row-action";

const { authState, providerStatus } = vi.hoisted(() => ({
  authState: vi.fn(),
  providerStatus: vi.fn<() => AuthProviderStatus>(),
}));

vi.mock("@clerk/react", () => ({
  useAuth: authState,
  SignInButton: ({ children }: { children: ReactNode }) => (
    <div aria-label="サインイン導線">{children}</div>
  ),
}));

vi.mock("../../../shared/lib/auth", () => ({ useAuthProviderStatus: providerStatus }));

const getToken = vi.fn(async () => "token");

function openTicket(overrides: Partial<PublicTicketType> = {}): PublicTicketType {
  const now = Date.now();
  return {
    id: 7,
    name: "General",
    capacity: 10,
    reserved: 0,
    registration_starts_at: new Date(now - 60_000).toISOString(),
    registration_ends_at: new Date(now + 60_000).toISOString(),
    ...overrides,
  };
}

function EventQueryObserver() {
  const query = useQuery(publicEventQueryOptions(42));
  return <span>{query.data?.name}</span>;
}

type FetchHandler = (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>;

// 参加者名の取得（/api/profile）は既定で設定済みとして返し、それ以外を handler へ渡す。
function stubApi(
  handler: FetchHandler,
  profile: () => Promise<Response> = async () => Response.json({ name: "参加者" }),
) {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL, init?: RequestInit) =>
      input === "/api/profile" ? profile() : handler(input, init),
    ),
  );
}

function renderRow(ticket = openTicket(), extra?: ReactNode) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = render(
    <QueryClientProvider client={queryClient}>
      {extra}
      <TicketRowAction
        eventId={42}
        ticket={ticket}
        eventEndsAt={new Date(Date.now() + 120_000).toISOString()}
      >
        {({ status, action, feedback }) => (
          <div>
            {status}
            {action}
            {feedback}
          </div>
        )}
      </TicketRowAction>
    </QueryClientProvider>,
  );
  return Object.assign(view, { queryClient });
}

function signedIn() {
  providerStatus.mockReturnValue("ready");
  authState.mockReturnValue({ isLoaded: true, isSignedIn: true, userId: "user_1", getToken });
}

beforeEach(() => {
  providerStatus.mockReturnValue("ready");
  authState.mockReturnValue({ isLoaded: true, isSignedIn: false, userId: null, getToken });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("券種行の申込操作", () => {
  it("未ログインでは受付状態を示し、申込ボタンからログインへ誘導する", () => {
    const fetchMock = vi.fn();
    stubApi(fetchMock);

    renderRow();

    expect(screen.getByText("受付中")).toBeTruthy();
    const guide = screen.getByLabelText("サインイン導線");
    expect(guide.textContent).toBe("ログインして申し込む");
    expect(screen.getByRole("button", { name: "Generalをログインして申し込む" })).toBeTruthy();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("受付中でなければ未ログインでも申込ボタンを出さない", () => {
    renderRow(openTicket({ reserved: 10 }));

    expect(screen.getByText("満席")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("認証設定の読込中は申込ボタンを無効にし、取得失敗時はボタンを出さない", () => {
    providerStatus.mockReturnValue("loading");
    const view = renderRow();
    expect(screen.getByRole("button", { name: "Generalを申し込む" }).hasAttribute("disabled")).toBe(
      true,
    );

    providerStatus.mockReturnValue("error");
    view.unmount();
    renderRow();
    expect(screen.getByText("受付中")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("Clerk の読込中は申込ボタンを無効にする", () => {
    authState.mockReturnValue({ isLoaded: false, isSignedIn: undefined, userId: null, getToken });

    renderRow();

    expect(screen.getByRole("button", { name: "Generalを申し込む" }).hasAttribute("disabled")).toBe(
      true,
    );
  });

  it("申込履歴を取得し終えるまで申込ボタンを無効にする", async () => {
    signedIn();
    let resolveHistory: ((response: Response) => void) | undefined;
    const fetchMock = vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          resolveHistory = resolve;
        }),
    );
    stubApi(fetchMock);

    renderRow();

    const button = screen.getByRole("button", { name: "Generalを申し込む" });
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(button.hasAttribute("disabled")).toBe(true);
    resolveHistory?.(Response.json([]));
    await waitFor(() => expect(button.hasAttribute("disabled")).toBe(false));
  });

  it("申込すると同じ行で申込済みとキャンセルを表示する", async () => {
    signedIn();
    let registered = false;
    stubApi(
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (input === "/api/registrations" && !init?.method)
          return Response.json(
            registered
              ? [
                  {
                    ticket_type_id: 7,
                    event_name: "Event",
                    ticket_name: "General",
                    status: "active",
                  },
                ]
              : [],
          );
        if (input === "/api/registrations" && init?.method === "POST") {
          registered = true;
          return Response.json({ status: "registered" }, { status: 201 });
        }
        throw new Error(`Unexpected request: ${input}`);
      }),
    );

    renderRow();

    const button = screen.getByRole("button", { name: "Generalを申し込む" });
    await waitFor(() => expect(button.hasAttribute("disabled")).toBe(false));
    fireEvent.click(button);

    expect(await screen.findByText("申し込みました")).toBeTruthy();
    expect(screen.getByText("申込済み")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Generalの申込をキャンセル" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Generalを申し込む" })).toBeNull();
  });

  it("キャンセル済みの券種は再申込できないことを示す", async () => {
    signedIn();
    stubApi(
      vi.fn(async () =>
        Response.json([
          { ticket_type_id: 7, event_name: "Event", ticket_name: "General", status: "cancelled" },
        ]),
      ),
    );

    renderRow();

    expect(await screen.findByText("キャンセル済み")).toBeTruthy();
    expect(screen.getByText("再申込はできません")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("申込APIのエラーを再取得エラーと区別して表示する", async () => {
    signedIn();
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (input === "/api/registrations" && !init?.method) return Response.json([]);
      if (input === "/api/registrations" && init?.method === "POST")
        return Response.json({ error: "registration_ended" }, { status: 400 });
      throw new Error(`Unexpected request: ${input}`);
    });
    stubApi(fetchMock);

    renderRow();

    const button = screen.getByRole("button", { name: "Generalを申し込む" });
    await waitFor(() => expect(button.hasAttribute("disabled")).toBe(false));
    fireEvent.click(button);

    expect(await screen.findByText("受付は終了しました。")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "再試行" })).toBeNull();
  });

  it("申込履歴の取得失敗を表示し、再試行で回復する", async () => {
    signedIn();
    let historyRequests = 0;
    stubApi(
      vi.fn(async () => {
        historyRequests += 1;
        if (historyRequests === 1) throw new TypeError("history unavailable");
        return Response.json([]);
      }),
    );

    renderRow();

    expect(await screen.findByText("history unavailable")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Generalを申し込む" }).hasAttribute("disabled")).toBe(
      true,
    );
    fireEvent.click(screen.getByRole("button", { name: "再試行" }));
    await waitFor(() => expect(screen.queryByText("history unavailable")).toBeNull());
    expect(historyRequests).toBe(2);
  });

  it("イベント詳細の再取得だけ失敗した場合も、再試行で両方の状態を同期する", async () => {
    signedIn();
    let historyRequests = 0;
    let eventRequests = 0;
    stubApi(
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (input === "/api/registrations" && !init?.method) {
          historyRequests += 1;
          return Response.json([]);
        }
        if (input === "/api/registrations" && init?.method === "POST")
          return Response.json({ status: "registered" });
        if (input === "/api/events/42") {
          eventRequests += 1;
          if (eventRequests === 2) throw new TypeError("event refresh unavailable");
          return Response.json({
            id: 42,
            name: eventRequests === 1 ? "Event" : "Event refreshed",
            ticket_types: [],
          });
        }
        throw new Error(`Unexpected request: ${input}`);
      }),
    );

    renderRow(openTicket(), <EventQueryObserver />);

    expect(await screen.findByText("Event")).toBeTruthy();
    const button = screen.getByRole("button", { name: "Generalを申し込む" });
    await waitFor(() => expect(button.hasAttribute("disabled")).toBe(false));
    fireEvent.click(button);

    expect(
      await screen.findByText("申し込みました。状態を更新できませんでした。再試行してください。"),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "再試行" }));
    expect(await screen.findByText("Event refreshed")).toBeTruthy();
    expect(screen.queryByText(/状態を更新できませんでした/)).toBeNull();
    expect(historyRequests).toBe(3);
    expect(eventRequests).toBe(3);
  });

  it("参加者名が未設定なら申込ボタンを無効にし、参加者名の設定へ案内する", async () => {
    signedIn();
    stubApi(
      async () => Response.json([]),
      async () => Response.json({ name: "" }),
    );

    const { queryClient } = renderRow();

    expect(await screen.findByText(/参加者名の設定が必要です/)).toBeTruthy();
    const button = screen.getByRole("button", { name: "Generalを申し込む" });
    expect(button.hasAttribute("disabled")).toBe(true);
    expect(screen.queryByText(/参加者情報を取得できない/)).toBeNull();

    queryClient.setQueryData(participantNameKey("user_1"), "参加者");
    await waitFor(() => expect(button.hasAttribute("disabled")).toBe(false));
    expect(screen.queryByText(/参加者名の設定が必要です/)).toBeNull();
  });

  it("参加者情報の取得に失敗したら未設定とは区別して申込ボタンを無効にする", async () => {
    signedIn();
    stubApi(
      async () => Response.json([]),
      async () => new Response(null, { status: 500 }),
    );

    renderRow();

    expect(await screen.findByText(/参加者情報を取得できないため申し込めません/)).toBeTruthy();
    expect(screen.queryByText(/参加者名の設定が必要です/)).toBeNull();
    expect(screen.getByRole("button", { name: "Generalを申し込む" }).hasAttribute("disabled")).toBe(
      true,
    );
  });

  it("参加者名が未設定でも申込済みの券種はキャンセルできる", async () => {
    signedIn();
    stubApi(
      async () =>
        Response.json([
          { ticket_type_id: 7, event_name: "Event", ticket_name: "General", status: "active" },
        ]),
      async () => Response.json({ name: "" }),
    );

    renderRow();

    const cancel = await screen.findByRole("button", { name: "Generalの申込をキャンセル" });
    await waitFor(() => expect(cancel.hasAttribute("disabled")).toBe(false));
    expect(screen.queryByText(/参加者名の設定が必要です/)).toBeNull();
  });
});
