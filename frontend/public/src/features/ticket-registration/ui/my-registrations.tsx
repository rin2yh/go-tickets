import { useAuth } from "@clerk/react";
import { useQuery } from "@tanstack/react-query";
import { Badge } from "@go-tickets/ui/components/badge";
import { Button } from "@go-tickets/ui/components/button";
import type { MyRegistration } from "../api/registration";
import { registrationsQueryOptions, useRegistrationMutation } from "../model/registration-query";
import { RegistrationFeedback } from "./registration-feedback";

// 自分の申込一覧とキャンセル操作。Clerk でログイン済みの領域で使う。
export function MyRegistrations() {
  const { getToken, userId } = useAuth();
  const registrationsQuery = useQuery({
    ...registrationsQueryOptions(userId ?? "", getToken),
    enabled: Boolean(userId),
  });
  const { registrationMutation, retryMutation, run } = useRegistrationMutation({
    userId: userId ?? "",
    getToken,
    eventId: null,
  });

  return (
    <>
      {registrationsQuery.isSuccess && (
        <RegistrationList
          items={registrationsQuery.data}
          busy={registrationMutation.isPending}
          onCancel={(ticketTypeId) => run("cancel", ticketTypeId)}
        />
      )}
      {registrationsQuery.isPending && (
        <p role="status" className="mt-4">
          申込履歴を読み込み中…
        </p>
      )}
      <RegistrationFeedback
        queryError={registrationsQuery.error}
        actionError={registrationMutation.error}
        actionStatus={registrationMutation.data?.status}
        retrying={retryMutation.isPending || registrationsQuery.isFetching}
        onRetry={() => retryMutation.mutate()}
      />
    </>
  );
}

function RegistrationList({
  items,
  busy,
  onCancel,
}: {
  items: MyRegistration[];
  busy: boolean;
  onCancel: (ticketTypeId: number) => void;
}) {
  return (
    <ul className="grid list-none gap-3 p-0">
      {items.length === 0 && <li>申込済みのチケットはありません。</li>}
      {items.map((item) => (
        <li
          className="flex min-w-0 flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card p-4 sm:px-5"
          key={item.ticket_type_id}
        >
          <span className="min-w-0 break-words">
            {item.event_name} / {item.ticket_name}
          </span>
          <span className="flex items-center gap-3">
            <Badge variant={item.status === "active" ? "default" : "secondary"}>
              {item.status === "active" ? "申込中" : "キャンセル済み"}
            </Badge>
            {item.status === "active" && (
              <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() => onCancel(item.ticket_type_id)}
              >
                キャンセル
              </Button>
            )}
          </span>
        </li>
      ))}
    </ul>
  );
}
