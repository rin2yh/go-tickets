import { SignInButton, useAuth } from "@clerk/react";
import { type UseQueryResult, useQuery } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { Badge } from "@go-tickets/ui/components/badge";
import { Button } from "@go-tickets/ui/components/button";
import type { PublicTicketType } from "../../../entities/event";
import { participantNameQueryOptions } from "../../../entities/participant";
import { useAuthProviderStatus } from "../../../shared/lib/auth";
import { registrationsQueryOptions, useRegistrationMutation } from "../model/registration-query";
import {
  availabilityStatus,
  cancelBlockReason,
  type ParticipantNameState,
  registerBlockReason,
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
// 押せないボタンは消さずに disabled にし、理由の文を常に添える（読込中・処理中は除く）。
export function TicketRowAction(props: TicketRowActionProps) {
  const authStatus = useAuthProviderStatus();
  const now = useCurrentTime();
  const reasonId = useId();
  if (authStatus === "ready") return <ClerkTicketRowAction {...props} now={now} />;

  const status = availabilityStatus(props.ticket, props.eventEndsAt, now);
  if (authStatus === "loading" || now === null)
    return props.children({
      status: <TicketStatusBadge status={status} />,
      action: <RegisterButton ticketName={props.ticket.name} busy />,
      feedback: null,
    });
  // 認証基盤を読めないときは、受付中なら操作を出さない（押しても申し込めないため）。
  const reason = signedOutReason(props, now);
  return props.children({
    status: <TicketStatusBadge status={status} />,
    action: reason ? (
      <RegisterButton ticketName={props.ticket.name} reasonId={reasonId} disabled />
    ) : null,
    feedback: <BlockReason id={reasonId} reason={reason} />,
  });
}

function signedOutReason({ ticket, eventEndsAt }: TicketRowActionProps, now: number) {
  return registerBlockReason({ ticket, eventEndsAt, now, participantName: "ready" });
}

function ClerkTicketRowAction(props: TicketRowActionProps & { now: number | null }) {
  const { isLoaded, isSignedIn, userId } = useAuth();
  const reasonId = useId();
  if (isLoaded && isSignedIn && userId)
    return <SignedInTicketRowAction {...props} userId={userId} />;

  const status = availabilityStatus(props.ticket, props.eventEndsAt, props.now);
  if (!isLoaded || props.now === null)
    return props.children({
      status: <TicketStatusBadge status={status} />,
      action: <RegisterButton ticketName={props.ticket.name} busy />,
      feedback: null,
    });

  const reason = signedOutReason(props, props.now);
  return props.children({
    status: <TicketStatusBadge status={status} />,
    action: reason ? (
      <RegisterButton ticketName={props.ticket.name} reasonId={reasonId} disabled />
    ) : (
      <SignInButton mode="modal">
        <Button size="sm" aria-label={`${props.ticket.name}をログインして申し込む`}>
          ログインして申し込む
        </Button>
      </SignInButton>
    ),
    feedback: <BlockReason id={reasonId} reason={reason} />,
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
  const reasonId = useId();
  const registrationsQuery = useQuery(registrationsQueryOptions(userId, getToken));
  const nameState = participantNameState(useQuery(participantNameQueryOptions(userId, getToken)));
  const { registrationMutation, retryMutation, run } = useRegistrationMutation({
    userId,
    getToken,
    eventId,
  });
  const registrations = registrationsQuery.data ?? [];
  const registration = registrations.find((item) => item.ticket_type_id === ticket.id);
  const status = ticketStatus(ticket, eventEndsAt, now, registrations);
  const busy = registrationMutation.isPending || registrationsQuery.isPending || now === null;
  const reason = busy
    ? null
    : signedInReason({ ticket, eventEndsAt, now, registration, participantName: nameState });

  return children({
    status: <TicketStatusBadge status={status} />,
    action: (
      <SignedInAction
        active={registration?.status === "active"}
        ticketName={ticket.name}
        busy={busy}
        reasonId={reason ? reasonId : undefined}
        // 参加者名の取得中や申込履歴の取得失敗は、理由の文を出さずに押せなくする。
        unavailable={nameState === "pending" || registrationsQuery.isError}
        onRegister={() => run("register", ticket.id)}
        onCancel={() => run("cancel", ticket.id)}
      />
    ),
    feedback: (
      <>
        <BlockReason id={reasonId} reason={reason} />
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

type RegisterBlockInput = Parameters<typeof registerBlockReason>[0];

// 申込済みならキャンセルを、それ以外は申込を押せない理由を返す。時刻未確定なら判定しない。
function signedInReason(input: Omit<RegisterBlockInput, "now"> & { now: number | null }) {
  if (input.registration?.status === "active") return cancelBlockReason(input.registration);
  if (input.now === null) return null;
  return registerBlockReason({ ...input, now: input.now });
}

// 申込済みならキャンセル、それ以外は申込のボタン。reasonId があれば理由があるので押せない。
function SignedInAction({
  active,
  ticketName,
  busy,
  reasonId,
  unavailable,
  onRegister,
  onCancel,
}: {
  active: boolean;
  ticketName: string;
  busy: boolean;
  reasonId: string | undefined;
  unavailable: boolean;
  onRegister: () => void;
  onCancel: () => void;
}) {
  if (active)
    return (
      <CancelButton
        ticketName={ticketName}
        busy={busy}
        disabled={Boolean(reasonId)}
        reasonId={reasonId}
        onClick={onCancel}
      />
    );
  return (
    <RegisterButton
      ticketName={ticketName}
      busy={busy}
      disabled={Boolean(reasonId) || unavailable}
      reasonId={reasonId}
      onClick={onRegister}
    />
  );
}

// 参加者名が未設定だと申込 API は participant_name_required を返すため、申込前に確かめる。
function participantNameState(query: UseQueryResult<string>): ParticipantNameState {
  if (query.isError) return "error";
  if (query.isPending) return "pending";
  return query.data ? "ready" : "missing";
}

function BlockReason({ id, reason }: { id: string; reason: string | null }) {
  if (!reason) return null;
  return (
    <p id={id} className="mt-3 mb-0 text-sm text-muted-foreground">
      {reason}
    </p>
  );
}

function RegisterButton({
  ticketName,
  busy = false,
  disabled = false,
  reasonId,
  onClick,
}: {
  ticketName: string;
  busy?: boolean;
  disabled?: boolean;
  reasonId?: string;
  onClick?: () => void;
}) {
  return (
    <Button
      size="sm"
      disabled={busy || disabled}
      aria-busy={busy || undefined}
      aria-describedby={reasonId}
      aria-label={`${ticketName}を申し込む`}
      onClick={onClick}
    >
      {busy ? "処理中…" : "申し込む"}
    </Button>
  );
}

function CancelButton({
  ticketName,
  busy,
  disabled,
  reasonId,
  onClick,
}: {
  ticketName: string;
  busy: boolean;
  disabled: boolean;
  reasonId?: string;
  onClick: () => void;
}) {
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={busy || disabled}
      aria-busy={busy || undefined}
      aria-describedby={reasonId}
      aria-label={`${ticketName}の申込をキャンセル`}
      onClick={onClick}
    >
      {busy ? "処理中…" : "キャンセル"}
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
