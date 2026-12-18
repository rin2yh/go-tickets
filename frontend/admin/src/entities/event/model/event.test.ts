import { describe, expect, it } from "vitest";
import { validateEventInput, type EventInput } from "./event";

const draft: EventInput = {
  name: "Go Conference",
  description: "",
  starts_at: null,
  ends_at: null,
  venue_name: null,
  venue_address: null,
  publication_status: "draft",
};

/** 絵文字と日本語を交互に並べた n 文字。UTF-16 の長さでは上限と食い違う。 */
function mixed(n: number) {
  return [..."😀あ".repeat(Math.ceil(n / 2))].slice(0, n).join("");
}

describe("validateEventInput", () => {
  it("accepts a draft with only a name", () => {
    expect(validateEventInput(draft)).toEqual({});
  });

  it.each([
    ["", "イベント名を入力してください"],
    ["   ", "イベント名を入力してください"],
    ["a".repeat(201), "イベント名は200文字以内で入力してください"],
  ])("rejects the name %j", (name, message) => {
    expect(validateEventInput({ ...draft, name })).toEqual({ name: message });
  });

  // 絵文字（サロゲートペア）は UTF-16 では 2 つと数えるが、backend と同じく 1 文字と数える。
  it.each([
    ["200 emoji", "😀".repeat(200)],
    ["200 mixed characters", "あ😀a".repeat(66) + "𠮷𠮷"],
  ])("accepts a name of exactly 200 characters: %s", (_, name) => {
    expect([...name]).toHaveLength(200);
    expect(validateEventInput({ ...draft, name })).toEqual({});
  });

  it("rejects a name of 201 characters including surrogate pairs", () => {
    expect(validateEventInput({ ...draft, name: "😀".repeat(201) })).toEqual({
      name: "イベント名は200文字以内で入力してください",
    });
  });

  it.each([
    ["description", "description", 10000, "イベント説明は10,000文字以内で入力してください"],
    ["venue_name", "venueName", 200, "会場名は200文字以内で入力してください"],
    ["venue_address", "venueAddress", 200, "会場住所は200文字以内で入力してください"],
  ] as const)(
    "%s は %i 文字まで通し、1 文字超えると項目のエラーにする",
    (key, field, max, message) => {
      expect(validateEventInput({ ...draft, [key]: mixed(max) })).toEqual({});
      expect(validateEventInput({ ...draft, [key]: mixed(max + 1) })).toEqual({ [field]: message });
    },
  );

  it("前後の空白も文字数に数える", () => {
    expect(validateEventInput({ ...draft, venue_name: ` ${mixed(199)} ` })).toEqual({
      venueName: "会場名は200文字以内で入力してください",
    });
  });

  it("requires a description and both datetimes when publishing", () => {
    expect(
      validateEventInput({ ...draft, description: " ", publication_status: "published" }),
    ).toEqual({
      description: "公開するイベントには説明が必要です",
      startsAt: "公開するイベントには開催開始日時が必要です",
      endsAt: "公開するイベントには開催終了日時が必要です",
    });
  });

  it.each([
    ["the same time", "2027-05-01T01:00:00.000Z"],
    ["an earlier time", "2027-05-01T00:00:00.000Z"],
  ])("rejects an end at %s as the start, even for a draft", (_, endsAt) => {
    expect(
      validateEventInput({ ...draft, starts_at: "2027-05-01T01:00:00.000Z", ends_at: endsAt }),
    ).toEqual({ endsAt: "開催終了日時は開始日時より後にしてください" });
  });
});
