import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import ReactMarkdown from "react-markdown";
import { remainingSeats, TicketRowAction } from "../../../features/ticket-registration";
import {
  formatEventSchedule,
  type PublicEvent,
  type PublicTicketType,
  publicEventQueryOptions,
} from "../../../entities/event";
import { AuthProvider } from "../../../shared/lib/auth";
import { QueryProvider } from "../../../shared/lib/query";
import { Alert } from "@go-tickets/ui/components/alert";
import { Button } from "@go-tickets/ui/components/button";
import { Card, CardContent } from "@go-tickets/ui/components/card";

export function PublicEventDetail() {
  return (
    <QueryProvider>
      <AuthProvider>
        <PublicEventDetailContent />
      </AuthProvider>
    </QueryProvider>
  );
}

function PublicEventDetailContent() {
  const eventId = Number(window.location.pathname.match(/^\/events\/(\d+)\/?$/)?.[1] ?? 0);
  const {
    data: event,
    error,
    isPending,
    refetch,
    isFetching,
  } = useQuery({
    ...publicEventQueryOptions(eventId),
    enabled: eventId > 0,
  });
  const status = eventQueryStatus(eventId, isPending, error, isFetching, () => void refetch());
  if (status) return status;
  if (!event) return null;

  return (
    <article className="min-w-0">
      <EventHeader event={event} />
      <EventTickets event={event} />
      <EventDescription description={event.description} />
    </article>
  );
}

function eventQueryStatus(
  eventId: number,
  isPending: boolean,
  error: Error | null,
  isFetching: boolean,
  retry: () => void,
): ReactNode {
  if (!eventId) return <Alert variant="destructive">イベントが見つかりません。</Alert>;
  if (isPending)
    return (
      <Card>
        <CardContent>
          <p aria-live="polite">イベントを読み込み中です。</p>
        </CardContent>
      </Card>
    );
  if (!error) return null;
  return (
    <Alert variant="destructive">
      <p>{error.message.includes("404") ? "イベントが見つかりません。" : error.message}</p>
      <Button variant="outline" size="sm" disabled={isFetching} onClick={retry}>
        再試行
      </Button>
    </Alert>
  );
}

const markdownClassName = [
  "min-w-0 leading-relaxed text-foreground [overflow-wrap:anywhere]",
  "[&>*+*]:mt-4",
  "[&_h1]:text-2xl [&_h1]:font-bold [&_h2]:text-xl [&_h2]:font-semibold",
  "[&_h3]:text-lg [&_h3]:font-semibold [&_h4]:font-semibold",
  "[&_:is(h1,h2,h3,h4)]:mt-8 [&_:is(h1,h2,h3,h4)]:leading-snug",
  "[&_a]:text-primary [&_a]:underline [&_a]:underline-offset-4",
  "[&_ul]:list-disc [&_ol]:list-decimal [&_:is(ul,ol)]:pl-6 [&_li+li]:mt-1",
  "[&_blockquote]:border-l-4 [&_blockquote]:border-border [&_blockquote]:pl-4 [&_blockquote]:text-muted-foreground",
  "[&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_code]:text-sm",
  "[&_pre]:overflow-x-auto [&_pre]:rounded-md [&_pre]:bg-muted [&_pre]:p-4",
  "[&_pre_code]:bg-transparent [&_pre_code]:p-0",
].join(" ");

export function Markdown({ text }: { text: string }) {
  return (
    <div className={markdownClassName}>
      <ReactMarkdown>{text}</ReactMarkdown>
    </div>
  );
}

function EventHeader({ event }: { event: PublicEvent }) {
  const schedule = formatEventSchedule(event);
  const hasVenue = Boolean(event.venue_name || event.venue_address);
  return (
    <header className="mb-8">
      <h1 className="text-3xl font-bold tracking-tight break-words text-foreground sm:text-5xl">
        {event.name}
      </h1>
      {(schedule || hasVenue) && (
        <dl className="mt-5 grid gap-3 text-sm sm:text-base">
          {schedule && (
            <div className="grid gap-0.5 sm:grid-cols-[6rem_1fr] sm:gap-3">
              <dt className="font-semibold text-muted-foreground">開催日時</dt>
              <dd className="m-0 text-foreground">{schedule}</dd>
            </div>
          )}
          {hasVenue && (
            <div className="grid gap-0.5 sm:grid-cols-[6rem_1fr] sm:gap-3">
              <dt className="font-semibold text-muted-foreground">会場</dt>
              <dd className="m-0 min-w-0 text-foreground">
                <EventVenue name={event.venue_name} address={event.venue_address} />
              </dd>
            </div>
          )}
        </dl>
      )}
    </header>
  );
}

function EventVenue({ name, address }: { name: string | null; address: string | null }) {
  return (
    <>
      {name && <p className="m-0 font-semibold break-words">{name}</p>}
      {address && (
        <p className="m-0 break-words">
          {address}{" "}
          <a
            className="whitespace-nowrap text-primary underline underline-offset-4"
            href={`https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(address)}`}
            target="_blank"
            rel="noreferrer"
          >
            Google マップで見る
          </a>
        </p>
      )}
    </>
  );
}

function EventTickets({ event }: { event: PublicEvent }) {
  return (
    <section aria-labelledby="event-tickets">
      <h2 className="mb-4 text-xl font-semibold text-foreground" id="event-tickets">
        チケット
      </h2>
      {event.ticket_types.length === 0 ? (
        <Card>
          <CardContent>
            <p>申込可能なチケットはありません。</p>
          </CardContent>
        </Card>
      ) : (
        <ul className="grid list-none gap-3 p-0">
          {event.ticket_types.map((ticket) => (
            <TicketRow
              key={ticket.id}
              eventId={event.id}
              eventEndsAt={event.ends_at}
              ticket={ticket}
            />
          ))}
        </ul>
      )}
    </section>
  );
}

function TicketRow({
  eventId,
  eventEndsAt,
  ticket,
}: {
  eventId: number;
  eventEndsAt: string | null;
  ticket: PublicTicketType;
}) {
  return (
    <TicketRowAction eventId={eventId} ticket={ticket} eventEndsAt={eventEndsAt}>
      {({ status, action, feedback }) => (
        <li className="min-w-0 rounded-xl border border-border bg-card p-4 sm:px-5">
          <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <strong className="min-w-0 break-words">{ticket.name}</strong>
              {status}
            </div>
            <div className="ml-auto flex shrink-0 items-center gap-3">
              <span className="text-sm whitespace-nowrap text-muted-foreground">
                残席 {remainingSeats(ticket)}
              </span>
              {action}
            </div>
          </div>
          {feedback}
        </li>
      )}
    </TicketRowAction>
  );
}

function EventDescription({ description }: { description: string }) {
  if (!description.trim()) return null;
  return (
    <section className="mt-10" aria-labelledby="event-description">
      <h2 className="mb-4 text-xl font-semibold text-foreground" id="event-description">
        イベント説明
      </h2>
      <Markdown text={description} />
    </section>
  );
}
