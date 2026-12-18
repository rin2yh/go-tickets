import { SignInButton, useAuth } from "@clerk/react";
import { type UseQueryResult, useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Badge } from "@go-tickets/ui/components/badge";
import { Button } from "@go-tickets/ui/components/button";
import type { PublicTicketType } from "../../../entities/event";
import { participantNameQueryOptions } from "../../../entities/participant";
import { useAuthProviderStatus } from "../../../shared/lib/auth";
import { registrationsQueryOptions, useRegistrationMutation } from "../model/registration-query";
import {
  availabilityStatus,
  ticketStatus,
  useCurrentTime,
  type TicketStatus,
} from "../model/ticket-status";
import { RegistrationFeedback } from "./registration-feedback";

export interface TicketRowView {
  status: ReactNode;
  action: ReactNode;
  feedback: ReactNode;
}

interface TicketRowActionProps {
  eventId: number;
  ticket: PublicTicketType;
  eventEndsAt: string | null;
  children: (view: TicketRowView) => ReactNode;
}

// 券種行のうち、受付状態バッジ・申込操作・操作結果を担う。行の配置は呼び出し側が決める。
export function TicketRowAction(props: TicketRowActionProps) {
  const authStatus = useAuthProviderStatus();
  const now = useCurrentTime();
  if (authStatus === "ready") return <ClerkTicketRowAction {...props} now={now} />;

  const status = availabilityStatus(props.ticket, props.eventEndsAt, now);
  return props.children({
    status: <TicketStatusBadge status={status} />,
    action:
      authStatus === "loading" && status === "受付中" ? (
        <RegisterButton ticketName={props.ticket.name} disabled />
      ) : null,
    feedback: null,
  });
}

function ClerkTicketRowAction(props: TicketRowActionProps & { now: number | null }) {
  const { isLoaded, isSignedIn, userId } = useAuth();
  if (isLoaded && isSignedIn && userId)
    return <SignedInTicketRowAction {...props} userId={userId} />;

  const status = availabilityStatus(props.ticket, props.eventEndsAt, props.now);
  if (status !== "受付中")
    return props.children({
      status: <TicketStatusBadge status={status} />,
      action: null,
      feedback: null,
    });

  return props.children({
    status: <TicketStatusBadge status={status} />,
    action: isLoaded ? (
      <SignInButton mode="modal">
        <Button size="sm" aria-label={`${props.ticket.name}をログインして申し込む`}>
          ログインして申し込む
        </Button>
      </SignInButton>
    ) : (
      <RegisterButton ticketName={props.ticket.name} disabled />
    ),
    feedback: null,
  });
}

function SignedInTicketRowAction({
  eventId,
  ticket,
  eventEndsAt,
  children,
  now,
  userId,
}: TicketRowActionProps & { now: number | null; userId: string }) {
  const { getToken } = useAuth();
  const registrationsQuery = useQuery(registrationsQueryOptions(userId, getToken));
  const nameState = participantNameState(useQuery(participantNameQueryOptions(userId, getToken)));
  const { registrationMutation, retryMutation, run } = useRegistrationMutation({
    userId,
    getToken,
    eventId,
  });
  const status = ticketStatus(ticket, eventEndsAt, now, registrationsQuery.data ?? []);
  const busy = registrationMutation.isPending || !registrationsQuery.isSuccess;

  return children({
    status: <TicketStatusBadge status={status} />,
    action: (
      <SignedInAction
        status={status}
        ticketName={ticket.name}
        busy={busy}
        canRegister={nameState === "ready"}
        onRegister={() => run("register", ticket.id)}
        onCancel={() => run("cancel", ticket.id)}
      />
    ),
    feedback: (
      <>
        {status === "受付中" && <ParticipantNameNotice state={nameState} />}
        <RegistrationFeedback
          queryError={registrationsQuery.error}
          actionError={registrationMutation.error}
          actionStatus={registrationMutation.data?.status}
          retrying={retryMutation.isPending || registrationsQuery.isFetching}
          onRetry={() => retryMutation.mutate()}
        />
      </>
    ),
  });
}

function SignedInAction({
  status,
  ticketName,
  busy,
  canRegister,
  onRegister,
  onCancel,
}: {
  status: TicketStatus;
  ticketName: string;
  busy: boolean;
  canRegister: boolean;
  onRegister: () => void;
  onCancel: () => void;
}) {
  if (status === "申込済み")
    return (
      <Button
        variant="outline"
        size="sm"
        disabled={busy}
        aria-label={`${ticketName}の申込をキャンセル`}
        onClick={onCancel}
      >
        キャンセル
      </Button>
    );
  if (status === "キャンセル済み")
    return <span className="text-xs text-muted-foreground">再申込はできません</span>;
  if (status !== "受付中") return null;
  return (
    <RegisterButton ticketName={ticketName} disabled={busy || !canRegister} onClick={onRegister} />
  );
}

type ParticipantNameState = "pending" | "error" | "missing" | "ready";

// 参加者名が未設定だと申込 API は participant_name_required を返すため、申込前に確かめる。
function participantNameState(query: UseQueryResult<string>): ParticipantNameState {
  if (query.isError) return "error";
  if (query.isPending) return "pending";
  return query.data ? "ready" : "missing";
}

// 取得エラーと未設定を区別し、参加者名の設定欄（ページ下部の ClerkIsland）へ案内する。
const participantNameNotices: Record<ParticipantNameState, string | null> = {
  pending: null,
  ready: null,
  missing:
    "申し込むには参加者名の設定が必要です。ページ下部の「参加者名を設定」から登録してください。",
  error:
    "参加者情報を取得できないため申し込めません。ページ下部の「もう一度試す」から再取得してください。",
};

function ParticipantNameNotice({ state }: { state: ParticipantNameState }) {
  const notice = participantNameNotices[state];
  if (!notice) return null;
  return <p className="mt-3 mb-0 text-sm text-muted-foreground">{notice}</p>;
}

function RegisterButton({
  ticketName,
  disabled,
  onClick,
}: {
  ticketName: string;
  disabled: boolean;
  onClick?: () => void;
}) {
  return (
    <Button size="sm" disabled={disabled} aria-label={`${ticketName}を申し込む`} onClick={onClick}>
      申し込む
    </Button>
  );
}

const statusVariants: Record<TicketStatus, "default" | "secondary" | "outline"> = {
  確認中: "outline",
  受付前: "secondary",
  受付中: "default",
  受付終了: "secondary",
  満席: "secondary",
  申込済み: "default",
  キャンセル済み: "outline",
};

function TicketStatusBadge({ status }: { status: TicketStatus }) {
  return (
    <Badge variant={statusVariants[status]}>
      {status === "確認中" ? "受付状態を確認中…" : status}
    </Badge>
  );
}
