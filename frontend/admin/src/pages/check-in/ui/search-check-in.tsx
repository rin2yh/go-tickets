import { useState } from "react";
import { useAuth } from "@clerk/react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Alert } from "@go-tickets/ui/components/alert";
import { Button } from "@go-tickets/ui/components/button";
import { Input } from "@go-tickets/ui/components/input";
import { Label } from "@go-tickets/ui/components/label";
import { Progress } from "@go-tickets/ui/components/progress";
import { checkInsQueryOptions } from "../../../entities/check-in";
import { AttendeeList } from "./attendee-list";
import { Pagination } from "./pagination";

export interface CheckInSearchChange {
  event?: string;
  q?: string;
  page?: number;
}

export interface CheckInPageProps {
  eventId: string;
  q: string;
  page: number;
  onSearchChange: (next: CheckInSearchChange) => void;
}

export function SearchCheckIn({ eventId, q, page, onSearchChange }: CheckInPageProps) {
  const { getToken } = useAuth();
  const checkIns = useQuery({
    ...checkInsQueryOptions(eventId, q, page, getToken),
    placeholderData: keepPreviousData,
  });
  const data = checkIns.data;
  return (
    <section className="space-y-5" aria-label="受付">
      <SearchForm
        key={q}
        initial={q}
        onSubmit={(next) => onSearchChange({ q: next || undefined, page: undefined })}
      />
      {checkIns.isError && (
        <Alert variant="destructive" className="flex flex-wrap items-center justify-between gap-3">
          <span>
            {data
              ? "最新の受付状況を取得できません。表示は最新でない可能性があります。"
              : checkIns.error.message}
          </span>
          <Button variant="outline" onClick={() => void checkIns.refetch()}>
            再試行
          </Button>
        </Alert>
      )}
      {checkIns.isPending && <p aria-live="polite">受付状況を読み込み中です。</p>}
      {data && (
        <>
          <div className="max-w-md space-y-2">
            <strong className="block text-sm font-semibold">
              受付済み {data.checked_in} / {data.active}名
            </strong>
            <Progress value={data.checked_in} max={data.active} aria-label="受付状況" />
          </div>
          <AttendeeList eventId={eventId} items={data.items} />
          <Pagination
            total={data.total}
            page={page}
            onPageChange={(next) => onSearchChange({ page: next > 1 ? next : undefined })}
          />
        </>
      )}
    </section>
  );
}

function SearchForm({ initial, onSubmit }: { initial: string; onSubmit: (q: string) => void }) {
  const [value, setValue] = useState(initial);
  return (
    <form
      role="search"
      className="flex w-full max-w-md items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(value.trim());
      }}
    >
      <div className="grid flex-1 gap-2">
        <Label htmlFor="check-in-search">参加者名</Label>
        <Input
          id="check-in-search"
          type="search"
          className="h-11"
          maxLength={100}
          value={value}
          onChange={(e) => setValue(e.target.value)}
        />
      </div>
      <Button type="submit" size="lg" className="h-11">
        検索
      </Button>
    </form>
  );
}
