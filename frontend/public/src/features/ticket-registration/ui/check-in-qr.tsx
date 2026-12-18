import { useAuth } from "@clerk/react";
import { useQuery } from "@tanstack/react-query";
import { encode } from "uqr";
import { Alert } from "@go-tickets/ui/components/alert";
import { checkInQrPayload } from "../api/check-in-token";
import { checkInTokenQueryOptions } from "../model/check-in-token-query";

// 受付で読み取ってもらう QR と、読み取れないときの手入力用コード。
export function CheckInQr({
  id,
  ticketTypeId,
  ticketLabel,
}: {
  id: string;
  ticketTypeId: number;
  ticketLabel: string;
}) {
  const { getToken, userId } = useAuth();
  const tokenQuery = useQuery({
    ...checkInTokenQueryOptions(userId ?? "", ticketTypeId, getToken),
    enabled: Boolean(userId),
  });

  return (
    <div id={id} className="basis-full">
      {tokenQuery.isPending && (
        <p role="status" className="m-0 text-sm text-muted-foreground">
          QRコードを準備中…
        </p>
      )}
      {tokenQuery.isError && <Alert variant="destructive">{tokenQuery.error.message}</Alert>}
      {tokenQuery.isSuccess && (
        <figure className="m-0 flex flex-col items-center gap-2">
          <QrCodeSvg
            value={checkInQrPayload(tokenQuery.data)}
            label={`${ticketLabel}の受付用QRコード`}
          />
          <figcaption className="text-center text-xs text-muted-foreground">
            読み取れない場合は受付でこのコードを伝えてください
            <code className="mt-1 block break-all font-mono text-foreground">
              {tokenQuery.data}
            </code>
          </figcaption>
        </figure>
      )}
    </div>
  );
}

function QrCodeSvg({ value, label }: { value: string; label: string }) {
  const { size, data } = encode(value, { ecc: "M", border: 2 });
  const modules = data.flatMap((row, y) => row.flatMap((dark, x) => (dark ? [{ x, y }] : [])));

  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${size} ${size}`}
      shapeRendering="crispEdges"
      className="size-56 bg-white"
    >
      <rect width={size} height={size} fill="#fff" />
      {modules.map(({ x, y }) => (
        <rect key={`${x}-${y}`} x={x} y={y} width={1} height={1} fill="#000" />
      ))}
    </svg>
  );
}
