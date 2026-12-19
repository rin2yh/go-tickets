import { useState } from "react";
import { Button } from "@go-tickets/ui/components/button";
import { QrCheckIn } from "./qr-check-in";
import { EventPicker } from "./event-picker";
import { type CheckInPageProps, SearchCheckIn } from "./search-check-in";

export function CheckInPage({ eventId, q, page, onSearchChange }: CheckInPageProps) {
  return (
    <main className="mx-auto w-full max-w-[1120px] px-4 py-8 md:px-6 md:py-[34px] md:pb-[72px]">
      <h1 className="mb-6 text-2xl font-semibold tracking-tight text-foreground sm:text-3xl">
        チェックイン
      </h1>
      <div className="space-y-6">
        <EventPicker
          eventId={eventId}
          onChange={(event) =>
            onSearchChange({ event: event || undefined, q: undefined, page: undefined })
          }
        />
        {eventId ? (
          <CheckInBoard
            key={eventId}
            eventId={eventId}
            q={q}
            page={page}
            onSearchChange={onSearchChange}
          />
        ) : (
          <p className="text-sm text-muted-foreground">受付するイベントを選択してください。</p>
        )}
      </div>
    </main>
  );
}

type CheckInMode = "search" | "qr";

function CheckInBoard(props: CheckInPageProps) {
  const [mode, setMode] = useState<CheckInMode>("search");
  return (
    <div className="space-y-5">
      <ModeSwitch mode={mode} onChange={setMode} />
      {mode === "qr" ? (
        <QrCheckIn eventId={props.eventId} onSwitchToSearch={() => setMode("search")} />
      ) : (
        <SearchCheckIn {...props} />
      )}
    </div>
  );
}

function ModeSwitch({
  mode,
  onChange,
}: {
  mode: CheckInMode;
  onChange: (mode: CheckInMode) => void;
}) {
  const modes: [CheckInMode, string][] = [
    ["search", "名前で検索"],
    ["qr", "QRで受付"],
  ];
  return (
    <div role="group" aria-label="受付方法" className="flex gap-2">
      {modes.map(([value, label]) => (
        <Button
          key={value}
          variant={mode === value ? "default" : "outline"}
          className="h-11"
          aria-pressed={mode === value}
          onClick={() => onChange(value)}
        >
          {label}
        </Button>
      ))}
    </div>
  );
}
