import { describe, expect, it } from "vitest";
import { formatEventSchedule } from "./schedule";

describe("formatEventSchedule", () => {
  it("同じ日の開催日時は日付を繰り返さずに日本時間で表示する", () => {
    expect(
      formatEventSchedule({ starts_at: "2026-11-01T01:00:00Z", ends_at: "2026-11-01T03:00:00Z" }),
    ).toBe("2026年11月1日(日) 10:00〜12:00");
  });

  it("日をまたぐ開催日時は終了日も表示する", () => {
    expect(
      formatEventSchedule({ starts_at: "2026-11-01T01:00:00Z", ends_at: "2026-11-02T03:00:00Z" }),
    ).toBe("2026年11月1日(日) 10:00 〜 2026年11月2日(月) 12:00");
  });

  it("終了日時が未登録なら開始日時だけを表示する", () => {
    expect(formatEventSchedule({ starts_at: "2026-11-01T01:00:00Z", ends_at: null })).toBe(
      "2026年11月1日(日) 10:00",
    );
  });

  it("開始日時が未登録なら表示しない", () => {
    expect(formatEventSchedule({ starts_at: null, ends_at: "2026-11-01T03:00:00Z" })).toBeNull();
  });
});
