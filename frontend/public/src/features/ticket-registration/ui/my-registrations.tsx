import { useAuth } from "@clerk/react";
import { useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { Badge } from "@go-tickets/ui/components/badge";
import { Button } from "@go-tickets/ui/components/button";
import type { MyRegistration } from "../api/registration";
import { registrationsQueryOptions, useRegistrationMutation } from "../model/registration-query";
import { cancelBlockReason } from "../model/ticket-status";
import { CheckInQr } from "./check-in-qr";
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
        <RegistrationItem key={item.ticket_type_id} item={item} busy={busy} onCancel={onCancel} />
      ))}
    </ul>
  );
}

// 受付用 QR は有効な申込の行だけで、その場に展開する。キャンセルされた行では出さない。
function RegistrationItem({
  item,
  busy,
  onCancel,
}: {
  item: MyRegistration;
  busy: boolean;
  onCancel: (ticketTypeId: number) => void;
}) {
  const [qrOpen, setQrOpen] = useState(false);
  const reasonId = useId();
  const active = item.status === "active";
  // 処理中は理由を出さず、受付済みならキャンセルできない理由をボタンの下に常に示す。
  const reason = !active || busy ? null : cancelBlockReason(item);
  const qrId = `check-in-qr-${item.ticket_type_id}`;
  const label = `${item.event_name} / ${item.ticket_name}`;

  return (
    <li className="flex min-w-0 flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card p-4 sm:px-5">
      <span className="min-w-0 break-words">{label}</span>
      <span className="flex flex-wrap items-center gap-3">
        <Badge variant={active ? "default" : "secondary"}>
          {active ? "申込中" : "キャンセル済み"}
        </Badge>
        {active && (
          <>
            <QrToggle
              open={qrOpen}
              qrId={qrId}
              label={label}
              onToggle={() => setQrOpen((open) => !open)}
            />
            <CancelButton
              busy={busy}
              reasonId={reason ? reasonId : undefined}
              onClick={() => onCancel(item.ticket_type_id)}
            />
          </>
        )}
      </span>
      {reason && (
        <p id={reasonId} className="m-0 basis-full text-sm text-muted-foreground">
          {reason}
        </p>
      )}
      {active && qrOpen && (
        <CheckInQr id={qrId} ticketTypeId={item.ticket_type_id} ticketLabel={label} />
      )}
    </li>
  );
}

function QrToggle({
  open,
  qrId,
  label,
  onToggle,
}: {
  open: boolean;
  qrId: string;
  label: string;
  onToggle: () => void;
}) {
  return (
    <Button
      variant="outline"
      size="sm"
      aria-expanded={open}
      aria-controls={open ? qrId : undefined}
      aria-label={`${label}の受付用QRを${open ? "閉じる" : "表示"}`}
      onClick={onToggle}
    >
      {open ? "QRを閉じる" : "QRを表示"}
    </Button>
  );
}

// 理由があれば押せず、aria-describedby で理由の文を指す。処理中は理由を出さない。
function CancelButton({
  busy,
  reasonId,
  onClick,
}: {
  busy: boolean;
  reasonId: string | undefined;
  onClick: () => void;
}) {
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={busy || Boolean(reasonId)}
      aria-busy={busy || undefined}
      aria-describedby={reasonId}
      onClick={onClick}
    >
      {busy ? "処理中…" : "キャンセル"}
    </Button>
  );
}
